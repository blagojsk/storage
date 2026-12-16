package storage

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// PresignHost is the host a presigned URL from InMemoryObjectStorage points at. Not a real domain -
// it must never resolve, so a test that accidentally follows one fails rather than reaching
// something.
const PresignHost = "https://storage.invalid"

const defaultPresignTTL = 15 * time.Minute

// InMemoryObjectStorage is object storage for a consumer's own tests: a map.
//
// Lets the real handlers, the real services and the real database run with no bucket and no
// network. It is NOT a mock of the thing under test - the rules a consumer's suite asserts (who may
// upload, which types are refused, that a logo URL appears in a payload) live ABOVE this and would
// be just as true against Hetzner.
//
// What it deliberately cannot prove: that a presigned URL a real store mints actually works, or
// that the bucket's CORS policy is set. Neither is assertable without the real service, and both
// belong to the by-hand setup rather than to the code. The S3 tier's tests cover the wire; nothing
// covers the bucket.
//
// Safe for concurrent use, because a consumer's integration context is shared across a suite that
// may run in parallel.
type InMemoryObjectStorage struct {
	mu         sync.RWMutex
	objects    map[ObjectKey]StoredObject
	presignTTL time.Duration
}

var _ ObjectStorage = (*InMemoryObjectStorage)(nil)

// NewInMemoryObjectStorage builds an empty store whose presigned URLs last fifteen minutes.
func NewInMemoryObjectStorage() *InMemoryObjectStorage {
	return NewInMemoryObjectStorageWithTTL(defaultPresignTTL)
}

// NewInMemoryObjectStorageWithTTL is for a consumer asserting that its own configured lifetime
// reaches PresignGet.
func NewInMemoryObjectStorageWithTTL(presignTTL time.Duration) *InMemoryObjectStorage {
	return &InMemoryObjectStorage{objects: make(map[ObjectKey]StoredObject), presignTTL: presignTTL}
}

// Put stores a copy of data.
func (s *InMemoryObjectStorage) Put(_ context.Context, key ObjectKey, data []byte, contentType string) error {
	s.store(key, NewStoredObject(data, contentType))
	return nil
}

// PutStream stores exactly length bytes from r.
func (s *InMemoryObjectStorage) PutStream(_ context.Context, key ObjectKey, r io.Reader, length int64, contentType string) error {
	if length < 0 || length > math.MaxInt32 {
		return invalidArgument("length must be between 0 and %d, was: %d", math.MaxInt32, length)
	}
	// Exactly `length` bytes, not everything the reader has: an implementation that read to the end
	// would accept a stream whose length argument was wrong, and a consumer's test would then pass
	// against a store that will not.
	data := make([]byte, length)
	read, err := io.ReadFull(r, data)
	switch {
	case err == nil:
	case err == io.EOF || err == io.ErrUnexpectedEOF:
		return invalidArgument("stream ended after %d bytes, %d were declared", read, length)
	default:
		return err
	}
	s.store(key, NewStoredObject(data, contentType))
	return nil
}

// Get returns the stored object, or an *ObjectNotFoundError carrying the key.
func (s *InMemoryObjectStorage) Get(_ context.Context, key ObjectKey) (StoredObject, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	object, ok := s.objects[key]
	if !ok {
		return StoredObject{}, NewObjectNotFoundError(key, nil)
	}
	return object, nil
}

// Exists reports whether anything is stored under key.
func (s *InMemoryObjectStorage) Exists(_ context.Context, key ObjectKey) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.objects[key]
	return ok, nil
}

// Delete removes the object, quietly if it is not there.
func (s *InMemoryObjectStorage) Delete(_ context.Context, key ObjectKey) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.objects, key)
	return nil
}

// PresignGetFor returns a URL shaped like the real thing - a path, an expiry and a signature
// parameter - so a consumer asserting "the payload carries a fetchable link" asserts the shape a
// browser will get. STABLE for a given key and ttl, so an assertion on the whole URL is possible; a
// real signature is not stable, which is why nothing should assert on one.
func (s *InMemoryObjectStorage) PresignGetFor(_ context.Context, key ObjectKey, ttl time.Duration) (*url.URL, error) {
	raw := fmt.Sprintf("%s/%s?X-Amz-Expires=%d&X-Amz-Signature=in-memory", PresignHost, encodePath(key), floorSeconds(ttl))
	return url.Parse(raw)
}

// PresignGet is PresignGetFor with the lifetime the store was built with.
func (s *InMemoryObjectStorage) PresignGet(ctx context.Context, key ObjectKey) (*url.URL, error) {
	return s.PresignGetFor(ctx, key, s.presignTTL)
}

// Keys returns every key currently held, in order, for a test that wants to assert nothing was left
// behind. The slice is a copy.
func (s *InMemoryObjectStorage) Keys() []ObjectKey {
	s.mu.RLock()
	defer s.mu.RUnlock()
	keys := make([]ObjectKey, 0, len(s.objects))
	for key := range s.objects {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, ObjectKey.Compare)
	return keys
}

// Size is how many objects are held.
func (s *InMemoryObjectStorage) Size() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.objects)
}

// Clear forgets everything.
//
// A consumer's integration context caches this value for the whole run, so without a reset between
// tests every object written by every test stays resident - and one test's bytes are visible to the
// next, which is its own hazard.
func (s *InMemoryObjectStorage) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.objects)
}

func (s *InMemoryObjectStorage) store(key ObjectKey, object StoredObject) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.objects[key] = object
}

// floorSeconds is Java's Duration.toSeconds: whole seconds, rounded toward negative infinity.
func floorSeconds(d time.Duration) int64 {
	return int64(math.Floor(d.Seconds()))
}

// encodePath percent-encodes per segment the way Java's URLEncoder does with '+' turned into %20:
// every UTF-8 byte except ASCII letters, digits and ".-*_" becomes %XX. Done per segment because
// encoding the whole key would turn the separators themselves into %2F, and a '+' for a space is
// form encoding rather than path encoding.
func encodePath(key ObjectKey) string {
	segments := strings.Split(key.Value(), "/")
	for i, segment := range segments {
		var b strings.Builder
		for j := 0; j < len(segment); j++ {
			c := segment[j]
			if isPathSafe(c) {
				b.WriteByte(c)
			} else {
				fmt.Fprintf(&b, "%%%02X", c)
			}
		}
		segments[i] = b.String()
	}
	return strings.Join(segments, "/")
}

func isPathSafe(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
		c == '.' || c == '-' || c == '*' || c == '_'
}
