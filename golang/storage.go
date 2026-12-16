// Package storage is a small object-storage library, built to be shared between products that have
// nothing else in common.
//
// Its whole idea is a port that knows nothing about your domain: an object is a KEY, some BYTES and
// a CONTENT TYPE. No Listing, no Organization, no Order appears in any signature here, and none
// ever will.
//
// It also carries the two things that go wrong around object storage and are easy to get wrong the
// same way twice: keys built from filenames (see ObjectKey), and content types taken from whoever
// uploaded the file (see UploadInspector).
//
// This package is the port and everything that needs nothing but the standard library: ObjectKey,
// StoredObject, the errors, InMemoryObjectStorage, UnavailableObjectStorage, DeleteAfterCommit, the
// mode-driven FallbackStorage and upload inspection. The S3 adapter is the separate package
// github.com/blagojsk/storage/golang/s3, so a consumer that only wants the port does not
// inherit an S3 client or its CVE feed.
package storage

import (
	"context"
	"io"
	"net/url"
	"time"
)

// ObjectStorage is somewhere to keep bytes that are not in the database.
//
// The whole vocabulary is an ObjectKey, some bytes and a content type. Nothing here knows what a
// listing, an organization or an order is, and nothing here ever will - that is the mistake this
// library exists to undo.
//
// Reads are presigned, writes are not. PresignGet hands the browser a URL it fetches the object
// from directly, which is what makes a public page render images with no session and no proxying
// through the API. Writes go through the server, so the server can enforce what the bytes are
// before they land - see UploadInspector.
//
// Delete the ROW first, the object after the commit. A failed delete then leaks an unreferenced
// object, which costs storage; the other order leaves a live row pointing at nothing, which is a
// broken image on a page. DeleteAfterCommit does the registering.
//
// Failures are errors that match ErrStorage (errors.Is); the ctx bounds the call. Two
// implementations here need nothing: InMemoryObjectStorage for a consumer's own suite, and
// UnavailableObjectStorage for ModeOptional. The S3 one is a separate package.
type ObjectStorage interface {
	// Put stores the bytes under key, replacing anything already there.
	//
	// contentType is what a browser will be told this is when it fetches it back; take it from
	// InspectedUpload.ContentType rather than from whatever the uploader declared.
	Put(ctx context.Context, key ObjectKey, data []byte, contentType string) error

	// PutStream is the same, from a reader whose length is already known.
	//
	// The length is not optional and cannot be discovered: an S3 PUT needs a Content-Length up
	// front, so an implementation given a stream of unknown length would have to buffer the whole
	// thing - which is the case this method exists to avoid. A caller that does not know the length
	// has bytes, and should use Put.
	//
	// The reader is read once and NOT closed; closing what you opened stays the caller's, since only
	// the caller knows whether it wraps something reusable.
	PutStream(ctx context.Context, key ObjectKey, r io.Reader, length int64, contentType string) error

	// Get returns the bytes stored under key, for the SERVER's own use - embedding an asset in a
	// document it generates, or serving a stable URL a crawler will cache.
	//
	// Screens should not call this. Everywhere a browser needs the object, PresignGet is the answer:
	// it keeps the bytes out of the API's responses entirely.
	//
	// It fails with an *ObjectNotFoundError when nothing is stored under that key.
	Get(ctx context.Context, key ObjectKey) (StoredObject, error)

	// Exists reports whether anything is stored under key. A HEAD, not a GET - the answer is one bit
	// and the object can be megabytes.
	//
	// Worth its round trip only for a DERIVED key, where nothing in the database records whether an
	// object was ever written. A key RECORDED on a row is there by construction, and asking is one
	// request per image to render a gallery.
	Exists(ctx context.Context, key ObjectKey) (bool, error)

	// Delete removes the object. It succeeds quietly if it is already gone, so a retry is safe.
	Delete(ctx context.Context, key ObjectKey) error

	// PresignGetFor returns a URL a browser can fetch the object from directly, valid for ttl.
	//
	// The URL is a bearer token. It carries its own signature, so for its lifetime anyone holding
	// it reads that object with no session and no ownership check. Mint it only after those checks
	// have passed, and keep the ttl short; that is the whole of the protection.
	PresignGetFor(ctx context.Context, key ObjectKey, ttl time.Duration) (*url.URL, error)

	// PresignGet is the same, for the implementation's own configured lifetime.
	//
	// Here because almost every call site wants the deployment's answer rather than a number of its
	// own, and threading one through from configuration to each call is how two call sites end up
	// disagreeing.
	PresignGet(ctx context.Context, key ObjectKey) (*url.URL, error)
}
