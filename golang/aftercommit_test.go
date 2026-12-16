package storage_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"

	storage "github.com/blagojsk/storage/golang"
)

var afterCommitKey = storage.MustObjectKey("listings/5/photo")

func storedStore(t *testing.T) *storage.InMemoryObjectStorage {
	t.Helper()
	store := storage.NewInMemoryObjectStorage()
	if err := store.Put(context.Background(), afterCommitKey, []byte{1}, "image/png"); err != nil {
		t.Fatal(err)
	}
	return store
}

func exists(t *testing.T, store storage.ObjectStorage) bool {
	t.Helper()
	found, err := store.Exists(context.Background(), afterCommitKey)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestDeleteAfterCommitWithNoTransaction(t *testing.T) {
	store := storedStore(t)

	if err := storage.DeleteAfterCommit(context.Background(), store, afterCommitKey); err != nil {
		t.Fatal(err)
	}

	if exists(t, store) {
		t.Error("deletes immediately when there is nothing to wait for")
	}
}

func TestDeleteAfterCommitOnCommit(t *testing.T) {
	t.Run("the object survives until Commit actually runs, then is gone", func(t *testing.T) {
		store := storedStore(t)
		synchronization := storage.NewSynchronization()
		ctx := storage.ContextWithSynchronization(context.Background(), synchronization)

		if err := storage.DeleteAfterCommit(ctx, store, afterCommitKey); err != nil {
			t.Fatal(err)
		}
		if !exists(t, store) {
			t.Fatal("deleted before the commit")
		}

		synchronization.Commit()

		if exists(t, store) {
			t.Error("still there after the commit")
		}
	})

	t.Run("Commit runs each callback once, in order, and a second Commit does nothing", func(t *testing.T) {
		synchronization := storage.NewSynchronization()
		var order []int
		for i := range 3 {
			if err := synchronization.AfterCommit(func() { order = append(order, i) }); err != nil {
				t.Fatal(err)
			}
		}

		synchronization.Commit()
		synchronization.Commit()

		if len(order) != 3 || order[0] != 0 || order[1] != 1 || order[2] != 2 {
			t.Errorf("got %v", order)
		}
	})

	t.Run("the delete runs even when the request context is already cancelled", func(t *testing.T) {
		store := storedStore(t)
		synchronization := storage.NewSynchronization()
		ctx, cancel := context.WithCancel(storage.ContextWithSynchronization(context.Background(), synchronization))
		_ = storage.DeleteAfterCommit(ctx, &cancelAwareStorage{ObjectStorage: store}, afterCommitKey)

		cancel()
		synchronization.Commit()

		if exists(t, store) {
			t.Error("a cancelled request must not leak the object its committed row no longer points at")
		}
	})
}

// cancelAwareStorage refuses to delete under a cancelled context, as a real store would.
type cancelAwareStorage struct{ storage.ObjectStorage }

func (c *cancelAwareStorage) Delete(ctx context.Context, key storage.ObjectKey) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return c.ObjectStorage.Delete(ctx, key)
}

func TestDeleteAfterCommitOnRollback(t *testing.T) {
	store := storedStore(t)
	synchronization := storage.NewSynchronization()
	ctx := storage.ContextWithSynchronization(context.Background(), synchronization)

	if err := storage.DeleteAfterCommit(ctx, store, afterCommitKey); err != nil {
		t.Fatal(err)
	}
	synchronization.Rollback()
	synchronization.Commit()

	if !exists(t, store) {
		t.Error("clearing the synchronization without running it must never delete")
	}
}

func TestDeleteAfterCommitFailure(t *testing.T) {
	t.Run("a delete that fails after commit is logged, not returned - the caller's work already succeeded", func(t *testing.T) {
		var logged bytes.Buffer
		previous := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
		t.Cleanup(func() { slog.SetDefault(previous) })

		synchronization := storage.NewSynchronization()
		ctx := storage.ContextWithSynchronization(context.Background(), synchronization)
		if err := storage.DeleteAfterCommit(ctx, storage.NewUnavailableObjectStorage(), afterCommitKey); err != nil {
			t.Fatal(err)
		}

		synchronization.Commit() // must not panic or surface anything

		if !strings.Contains(logged.String(), "listings/5/photo") || !strings.Contains(logged.String(), "level=WARN") {
			t.Errorf("the leaked object was not logged: %q", logged.String())
		}
	})

	t.Run("the immediate path (no transaction) DOES return the error - there is no committed work to contradict", func(t *testing.T) {
		err := storage.DeleteAfterCommit(context.Background(), storage.NewUnavailableObjectStorage(), afterCommitKey)
		if !errors.Is(err, storage.ErrStorageUnavailable) {
			t.Errorf("got %v", err)
		}
	})

	t.Run("registering against a finished synchronization is refused rather than silently dropped", func(t *testing.T) {
		synchronization := storage.NewSynchronization()
		ctx := storage.ContextWithSynchronization(context.Background(), synchronization)
		synchronization.Commit()

		err := storage.DeleteAfterCommit(ctx, storage.NewInMemoryObjectStorage(), afterCommitKey)
		if !errors.Is(err, storage.ErrInvalidArgument) {
			t.Errorf("got %v", err)
		}
		synchronization.Rollback()
		if err := synchronization.AfterCommit(func() {}); !errors.Is(err, storage.ErrInvalidArgument) {
			t.Errorf("after Rollback: got %v", err)
		}
	})
}

func TestDeleteAfterCommitArguments(t *testing.T) {
	t.Run("a nil storage is refused", func(t *testing.T) {
		err := storage.DeleteAfterCommit(context.Background(), nil, afterCommitKey)
		if !errors.Is(err, storage.ErrInvalidArgument) || !strings.Contains(err.Error(), "storage") {
			t.Errorf("got %v", err)
		}
	})

	t.Run("the zero key is refused", func(t *testing.T) {
		err := storage.DeleteAfterCommit(context.Background(), storage.NewInMemoryObjectStorage(), storage.ObjectKey{})
		if !errors.Is(err, storage.ErrInvalidArgument) || !strings.Contains(err.Error(), "key") {
			t.Errorf("got %v", err)
		}
	})
}

func TestSynchronizationFrom(t *testing.T) {
	if storage.SynchronizationFrom(context.Background()) != nil {
		t.Error("a bare context has no synchronization")
	}
	synchronization := storage.NewSynchronization()
	if storage.SynchronizationFrom(storage.ContextWithSynchronization(context.Background(), synchronization)) != synchronization {
		t.Error("the synchronization on the context was not returned")
	}
}

func TestSynchronizationIsSafeForConcurrentUse(t *testing.T) {
	synchronization := storage.NewSynchronization()
	var mu sync.Mutex
	ran := 0
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = synchronization.AfterCommit(func() { mu.Lock(); ran++; mu.Unlock() })
		}()
	}
	wg.Wait()
	synchronization.Commit()
	if ran != 20 {
		t.Errorf("ran %d callbacks, want 20", ran)
	}
}
