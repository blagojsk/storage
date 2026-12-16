package storage

import (
	"bytes"
	"fmt"
)

// StoredObject is what came back out of the store: the bytes, and the content type they were stored
// under.
//
// The bytes are copied in and copied out, so nothing a caller keeps a reference to can change what
// another caller reads. Bytes rather than a stream because a stream is single-use: it could not be
// handed to two callers, asserted on twice, or re-read after a retry - and the size is already
// bounded by whatever UploadRule let in. Streaming an object too large to hold in memory is a
// separate method this library does not yet have (README, "Non-goals").
//
// The ContentType is the media type recorded when it was stored, never the one a caller declared at
// upload - see UploadInspector.
type StoredObject struct {
	bytes       []byte
	contentType string
}

// NewStoredObject copies data in. A nil slice is an empty object.
func NewStoredObject(data []byte, contentType string) StoredObject {
	return StoredObject{bytes: bytes.Clone(data), contentType: contentType}
}

// Bytes is a copy of the object's contents.
func (s StoredObject) Bytes() []byte { return bytes.Clone(s.bytes) }

// ContentType is the media type the object was stored under.
func (s StoredObject) ContentType() string { return s.contentType }

// Size is how many bytes, without copying them to find out.
func (s StoredObject) Size() int { return len(s.bytes) }

// Equal compares by VALUE. Comparing the slices by identity would make two objects holding the same
// bytes unequal and quietly weaken every assertion written against this type.
func (s StoredObject) Equal(other StoredObject) bool {
	return s.contentType == other.contentType && bytes.Equal(s.bytes, other.bytes)
}

// String is the size, not the bytes: printing them would put an object's contents in a log line.
func (s StoredObject) String() string {
	return fmt.Sprintf("StoredObject[contentType=%s, size=%d]", s.contentType, len(s.bytes))
}

// GoString keeps %#v from printing the bytes either.
func (s StoredObject) GoString() string { return s.String() }
