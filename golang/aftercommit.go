package storage

import (
	"context"
	"log/slog"
	"sync"
)

// Synchronization collects what must happen once the unit of work that dropped a database row has
// actually committed. It is the Go counterpart of the transaction synchronization the Java
// AfterCommit helper registers with: Go has no ambient transaction, so the caller's transaction
// wrapper owns one of these, puts it on the context with ContextWithSynchronization, and calls
// Commit after the database commit succeeds or Rollback when it does not.
//
//	sync := storage.NewSynchronization()
//	ctx := storage.ContextWithSynchronization(ctx, sync)
//	// ... delete the row inside the transaction, then:
//	storage.DeleteAfterCommit(ctx, objects, key)
//	// ... commit the transaction, then:
//	sync.Commit()
//
// Safe for concurrent use.
type Synchronization struct {
	mu        sync.Mutex
	callbacks []func()
	finished  bool
}

// NewSynchronization starts an empty, open synchronization.
func NewSynchronization() *Synchronization { return &Synchronization{} }

// AfterCommit registers fn to run when Commit is called. It fails once the synchronization has
// finished, because a callback registered then would silently never run - which, for a delete, is a
// leaked object nobody hears about.
func (s *Synchronization) AfterCommit(fn func()) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finished {
		return invalidArgument("the synchronization has already finished")
	}
	s.callbacks = append(s.callbacks, fn)
	return nil
}

// Commit runs the registered callbacks in order, once. Calling it again, or after Rollback, does
// nothing.
func (s *Synchronization) Commit() {
	s.mu.Lock()
	callbacks := s.callbacks
	s.callbacks, s.finished = nil, true
	s.mu.Unlock()
	for _, fn := range callbacks {
		fn()
	}
}

// Rollback discards the registered callbacks without running them: a rolled-back transaction must
// never delete the object its surviving row still points at.
func (s *Synchronization) Rollback() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callbacks, s.finished = nil, true
}

type synchronizationKey struct{}

// ContextWithSynchronization returns a context that DeleteAfterCommit registers against.
func ContextWithSynchronization(ctx context.Context, s *Synchronization) context.Context {
	return context.WithValue(ctx, synchronizationKey{}, s)
}

// SynchronizationFrom returns the synchronization on ctx, or nil if the context is outside any
// transaction.
func SynchronizationFrom(ctx context.Context) *Synchronization {
	s, _ := ctx.Value(synchronizationKey{}).(*Synchronization)
	return s
}

// DeleteAfterCommit deletes an object once the transaction that dropped its row has actually
// committed.
//
// Delete the ROW first, the object after the commit. Get the order wrong and a rolled-back
// transaction leaves a live row pointing at bytes that are gone - a broken image on a page, with
// nothing left to repair it from. This way round, a failed delete leaks an unreferenced object,
// which costs storage and nothing else.
//
// It registers the delete against the Synchronization on ctx, or performs it now if there is none.
// "No transaction" is not an error and is not a warning: a maintenance job, a test, or a caller
// outside any transaction has nothing to wait for, and the delete has the same meaning immediately.
// What would be an error is silently doing nothing, which is what a version of this that only ever
// registered would do.
//
// A failure after the commit is logged, not returned. The row is already gone and the caller's work
// already succeeded; propagating would fail a request that did everything right, to report a leaked
// object the caller cannot do anything about. The immediate path does return the error, because
// there is no committed work to contradict. The deferred delete runs on a context detached from
// ctx's cancellation, since the request that registered it may well be over by then.
func DeleteAfterCommit(ctx context.Context, storage ObjectStorage, key ObjectKey) error {
	if storage == nil {
		return invalidArgument("storage must not be nil")
	}
	if key == (ObjectKey{}) {
		return invalidArgument("key must not be the zero ObjectKey")
	}
	pending := SynchronizationFrom(ctx)
	if pending == nil {
		return storage.Delete(ctx, key)
	}
	detached := context.WithoutCancel(ctx)
	return pending.AfterCommit(func() {
		if err := storage.Delete(detached, key); err != nil {
			slog.WarnContext(detached,
				"Could not delete "+key.String()+" after commit; the object is now unreferenced and must be cleaned up out of band",
				"error", err)
		}
	})
}
