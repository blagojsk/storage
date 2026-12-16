package storage

import (
	"errors"
	"fmt"
)

// The sentinels below are what a caller matches with errors.Is. Every runtime failure this library
// reports matches ErrStorage, so a caller that only wants "storage went wrong" tests for one value;
// the more specific ones say which kind it was.
var (
	// ErrStorage matches every runtime failure this library reports: not found, refused,
	// unavailable and a rejected upload. An invalid ObjectKey is NOT one of these - see ObjectKey for
	// why - and neither is a bad argument.
	ErrStorage = errors.New("storage")

	// ErrObjectNotFound matches *ObjectNotFoundError: nothing is stored under the key.
	ErrObjectNotFound = errors.New("object not found")

	// ErrStorageAccess matches *StorageAccessError: the store answered, and the answer was a refusal.
	ErrStorageAccess = errors.New("storage access refused")

	// ErrStorageUnavailable matches *StorageUnavailableError: storage is not configured, or nothing
	// answered.
	ErrStorageUnavailable = errors.New("storage unavailable")

	// ErrUploadRejected matches *UploadRejectedError: an upload was refused before it reached the store.
	ErrUploadRejected = errors.New("upload rejected")

	// ErrInvalidKey matches *InvalidKeyError: a string is not a valid ObjectKey.
	ErrInvalidKey = errors.New("invalid object key")

	// ErrInvalidArgument matches a programming error at the call site: a rule with no formats, a
	// stream shorter than its declared length. Not a StorageError, for the same reason a bad key is not.
	ErrInvalidArgument = errors.New("invalid argument")
)

// invalidArgument builds an error that matches ErrInvalidArgument and reads as message.
func invalidArgument(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidArgument, fmt.Sprintf(format, args...))
}

// StorageError is everything this library reports at runtime, so a caller that only wants "storage
// went wrong" can match one type (or errors.Is(err, ErrStorage)).
//
// Storage failures are returned, never panicked: a caller that cannot recover passes the error
// up, and one that can inspects it with errors.As.
type StorageError struct {
	Message string
	Err     error
}

// NewStorageError builds a plain StorageError.
func NewStorageError(message string, cause error) *StorageError {
	return &StorageError{Message: message, Err: cause}
}

func (e *StorageError) Error() string { return e.Message }

func (e *StorageError) Unwrap() error { return e.Err }

// Is makes errors.Is(err, ErrStorage) true.
func (e *StorageError) Is(target error) bool { return target == ErrStorage }

// ObjectNotFoundError says nothing is stored under Key.
//
// Usually a fault rather than an ordinary outcome. A key a database row points at was written
// before the row and is deleted only after that row's transaction commits (see DeleteAfterCommit),
// so a pointer with nothing behind it means the two stores have drifted. It is separate from a
// missing ENTITY - answering a caller 404 here would tell them they asked for something that never
// existed, which is not what happened.
//
// ObjectStorage.Exists is the way to ASK, for the case where a key is derived and nothing records
// whether an object was ever written under it.
type ObjectNotFoundError struct {
	Key ObjectKey
	Err error
}

// NewObjectNotFoundError builds the error for key; cause may be nil.
func NewObjectNotFoundError(key ObjectKey, cause error) *ObjectNotFoundError {
	return &ObjectNotFoundError{Key: key, Err: cause}
}

func (e *ObjectNotFoundError) Error() string { return "No object at " + e.Key.String() }

func (e *ObjectNotFoundError) Unwrap() error { return e.Err }

// Is makes errors.Is match ErrObjectNotFound and ErrStorage.
func (e *ObjectNotFoundError) Is(target error) bool {
	return target == ErrObjectNotFound || target == ErrStorage
}

// StorageAccessError says the store answered, and the answer was a refusal.
//
// Distinct from StorageUnavailableError, which says nothing answered at all. This one carries the
// provider's own status and error code because they are the only thing that separates a wrong
// credential from a missing bucket from a policy that forbids the operation - all of which look
// identical from the call site, and none of which the library can tell apart without guessing at
// strings that differ per vendor.
//
// A 403 from an S3-compatible store is the usual one, and it is worth reading it twice: it is what
// both a bad secret key and a bucket that does not exist produce, because the store will not
// confirm the existence of a bucket to a caller it has not authenticated.
type StorageAccessError struct {
	Message string
	// StatusCode is the HTTP status the store answered, or 0 if there was none.
	StatusCode int
	// ErrorCode is the provider's own code (AccessDenied, NoSuchBucket, ...), or "" if the
	// response carried none.
	ErrorCode string
	Err       error
}

// NewStorageAccessError builds the error; cause may be nil.
func NewStorageAccessError(message string, statusCode int, errorCode string, cause error) *StorageAccessError {
	return &StorageAccessError{Message: message, StatusCode: statusCode, ErrorCode: errorCode, Err: cause}
}

func (e *StorageAccessError) Error() string { return e.Message }

func (e *StorageAccessError) Unwrap() error { return e.Err }

// Is makes errors.Is match ErrStorageAccess and ErrStorage.
func (e *StorageAccessError) Is(target error) bool {
	return target == ErrStorageAccess || target == ErrStorage
}

// StorageUnavailableError says storage is not configured, or the configured store cannot be reached.
//
// One error for both because they are the same thing to a caller: nothing can be written or read,
// and no change to the REQUEST would help. A missing credential and a refused connection differ
// only in who fixes it, and the message says which.
//
// When it is returned depends on the mode. In ModeRequired, FallbackStorage returns it while the
// storage is being built, so the application never comes up - a deployment with no bucket is broken
// rather than reduced, and startup is the cheapest place to find that out. In ModeOptional
// UnavailableObjectStorage returns it per call instead, and the consumer maps it to a 503.
type StorageUnavailableError struct {
	Message string
	Err     error
}

// NewStorageUnavailableError builds the error; cause may be nil.
func NewStorageUnavailableError(message string, cause error) *StorageUnavailableError {
	return &StorageUnavailableError{Message: message, Err: cause}
}

func (e *StorageUnavailableError) Error() string { return e.Message }

func (e *StorageUnavailableError) Unwrap() error { return e.Err }

// Is makes errors.Is match ErrStorageUnavailable and ErrStorage.
func (e *StorageUnavailableError) Is(target error) bool {
	return target == ErrStorageUnavailable || target == ErrStorage
}

// InvalidKeyError says a string is not a valid ObjectKey. Not a StorageError: a key is assembled
// from values the caller controls, so a bad one is a programming error at the composition site, not
// a refusal an end user can act on.
type InvalidKeyError struct {
	Message string
}

func (e *InvalidKeyError) Error() string { return e.Message }

// Is makes errors.Is(err, ErrInvalidKey) true.
func (e *InvalidKeyError) Is(target error) bool { return target == ErrInvalidKey }
