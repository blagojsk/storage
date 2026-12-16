package storage

import (
	"context"
	"io"
	"net/url"
	"time"
)

// DefaultUnavailableMessage is the library's own message for an unconfigured store, which names the
// two properties.
const DefaultUnavailableMessage = "Object storage is not configured. Set storage.s3.access-key and" +
	" storage.s3.secret-key. The bucket must already exist; this library never creates one."

// UnavailableObjectStorage is the implementation installed in ModeOptional when no credentials are
// configured: every call refuses with a *StorageUnavailableError, which a consumer maps to a 503.
//
// A null object rather than a nil value, so nothing downstream has to ask whether storage exists.
// The alternative - every caller checking - is how one call site ends up not checking, and a
// developer with no credentials gets a nil dereference instead of a message naming the two
// properties to set.
//
// Exists and Delete refuse too, and that is deliberate. A null object that answered "no, there is
// no logo" and swallowed deletes would make an unconfigured deployment indistinguishable from a
// configured bucket that happens to be empty - a consumer would ship the difference without
// noticing, and the screens would look right the whole time. A consumer that genuinely wants the
// soft answer matches ErrStorageUnavailable at its own call site, where the decision is visible and
// testable.
type UnavailableObjectStorage struct {
	message string
}

var _ ObjectStorage = (*UnavailableObjectStorage)(nil)

// NewUnavailableObjectStorage builds one with the library's own message.
func NewUnavailableObjectStorage() *UnavailableObjectStorage {
	return NewUnavailableObjectStorageWithMessage(DefaultUnavailableMessage)
}

// NewUnavailableObjectStorageWithMessage builds one with the consumer's message. Worth using: only
// the consumer knows which environment variables its deployment actually spells these as, and what
// stops working without them.
func NewUnavailableObjectStorageWithMessage(message string) *UnavailableObjectStorage {
	return &UnavailableObjectStorage{message: message}
}

// Put refuses.
func (u *UnavailableObjectStorage) Put(context.Context, ObjectKey, []byte, string) error {
	return u.refuse()
}

// PutStream refuses.
func (u *UnavailableObjectStorage) PutStream(context.Context, ObjectKey, io.Reader, int64, string) error {
	return u.refuse()
}

// Get refuses.
func (u *UnavailableObjectStorage) Get(context.Context, ObjectKey) (StoredObject, error) {
	return StoredObject{}, u.refuse()
}

// Exists refuses; see the type's comment for why it does not answer false.
func (u *UnavailableObjectStorage) Exists(context.Context, ObjectKey) (bool, error) {
	return false, u.refuse()
}

// Delete refuses.
func (u *UnavailableObjectStorage) Delete(context.Context, ObjectKey) error { return u.refuse() }

// PresignGetFor refuses.
func (u *UnavailableObjectStorage) PresignGetFor(context.Context, ObjectKey, time.Duration) (*url.URL, error) {
	return nil, u.refuse()
}

// PresignGet refuses.
func (u *UnavailableObjectStorage) PresignGet(context.Context, ObjectKey) (*url.URL, error) {
	return nil, u.refuse()
}

func (u *UnavailableObjectStorage) refuse() error {
	return NewStorageUnavailableError(u.message, nil)
}
