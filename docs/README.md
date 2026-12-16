# Behaviour

What each part of the library promises, in both languages, as requirements with the scenarios that prove them. The
shared fixtures in `testdata/` hold the exact keys, uploads and mode messages both suites assert.

| Page | Covers |
|---|---|
| [storage-port](specs/storage-port.md) | `ObjectStorage`, its seven methods, its errors and its three implementations |
| [object-key](specs/object-key.md) | `ObjectKey`: what it refuses, what it allows, derived and recorded keys |
| [upload-inspection](specs/upload-inspection.md) | `UploadRule` and `UploadInspector`: magic bytes, decoding, refusals |
| [storage-modes](specs/storage-modes.md) | `storage.mode`, `required` and `optional`, and the configuration matrix |
| [s3-adapter](specs/s3-adapter.md) | the S3 adapter: addressing, presigning, timeouts, error mapping |
| [transactional-cleanup](specs/transactional-cleanup.md) | deleting an object after the transaction that dropped its row |
| [go-library](specs/go-library.md) | the Go module, its packages and its gates |
| [testing](specs/testing.md) | coverage per module and asserting the wire |
