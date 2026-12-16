# go-library Specification

## Purpose
The Go module in `golang/`, one of the repository's two maintained implementations, ports the Java library's
behaviour, gates and release tags.

## Requirements

### Requirement: The Go module mirrors the Java modules package for package
The repository SHALL contain a Go module, `github.com/blagojsk/storage/golang` (`go 1.27`), with package
`storage` for everything `storage-core` held and package `storage/s3` for everything `storage-s3` held. Every public
type and behaviour SHALL be ported with the same semantics, refusals and key and URL formats, and every Java test
class SHALL have a Go test with the same cases.

#### Scenario: A port-only consumer pulls no S3 dependency
- **WHEN** a consumer imports package `storage` alone
- **THEN** `go list -deps` shows nothing under `github.com/aws/`

#### Scenario: The adapter never reaches the SDK's ambient credential chain
- **WHEN** `go list -deps` runs on package `storage/s3`
- **THEN** it lists none of `aws-sdk-go-v2/config`, `feature/ec2/imds`, `service/sso` or `service/sts`

### Requirement: Refusals are typed errors that match sentinels
Every runtime failure SHALL be an error value that matches `ErrStorage` with `errors.Is`, and one of
`ErrObjectNotFound`, `ErrStorageAccess`, `ErrStorageUnavailable` or `ErrUploadRejected` for its kind. An invalid
`ObjectKey` (`ErrInvalidKey`) and an invalid argument (`ErrInvalidArgument`) SHALL NOT match `ErrStorage`.

#### Scenario: A caller matches the broad and the narrow kind
- **WHEN** an adapter returns an `ObjectNotFoundError`
- **THEN** `errors.Is` matches both `ErrObjectNotFound` and `ErrStorage`
- **AND** `errors.As` yields the error with its `Key`

#### Scenario: A bad key is not a storage error
- **WHEN** `NewObjectKey` refuses `"a/../b"`
- **THEN** the error matches `ErrInvalidKey` and not `ErrStorage`

### Requirement: Upload inspection reads the same facts in the same order
`UploadInspector.Inspect` SHALL check size, format, dimensions and minimum edge, the declared pixel bound, then decode,
in that order, refusing with the Java library's reasons. PNG, JPEG, GIF, BMP and TIFF SHALL be measured from the header
and proved by decoding; an unreadable header is `ReasonUndecodable`. PDF, WEBP, HEIC and AVIF SHALL pass unmeasured. BMP
and TIFF are decoded by `golang.org/x/image`, the one dependency of package `storage` beyond the standard library: the
standard library decodes neither, and two hardened decoders are more than a few hundred lines of well-scoped Go.

#### Scenario: A header that declares a bomb is refused before decoding
- **WHEN** a PNG header declares 20000x20000 pixels against a bound of 50 megapixels
- **THEN** the upload is refused with `ReasonTooLarge` and a message naming pixels

#### Scenario: A forged header checksum does not hide a bomb
- **WHEN** a PNG header with a zeroed checksum declares 20000x20000 pixels
- **THEN** the upload is refused with `ReasonTooLarge`, because PNG dimensions are read from the IHDR chunk without
  verifying its checksum

#### Scenario: HEIC keeps its own reason
- **WHEN** a HEIC is inspected against a rule that does not allow it
- **THEN** the refusal is `ReasonHEICUnsupported` and its message names JPEG as the way out

### Requirement: The S3 adapter's wire is asserted, not round-tripped
`s3.Storage` SHALL be tested against a local `net/http/httptest` server that records the requests the SDK sends: the
`Host` header and request line for each addressing style, the PUT body and `Content-Length`, the SigV4 query parameters
of a presigned URL, that a retryable status is attempted once, and the mapping of each response to an error. No test
SHALL reach a bucket, and none SHALL need Docker or MinIO.

#### Scenario: A retryable status is attempted exactly once
- **WHEN** the store answers a PUT with 503
- **THEN** the call returns an `ErrStorageAccess` error and the store saw exactly one request

#### Scenario: A refused connection is unavailable, naming the endpoint
- **WHEN** nothing listens at the endpoint
- **THEN** the call returns an `ErrStorageUnavailable` error whose message contains the endpoint

### Requirement: The Go gates bind every change
`golang/scripts/coverage-floor.sh` SHALL fail when any package's statement coverage under `go test -race` is below
90%. `./gate.sh` SHALL run `gofmt -l` (which must print nothing), `go vet`, a pinned `staticcheck`, the
coverage floor, and a pinned `govulncheck`. Go sources, `go.mod` and `go.sum` SHALL be checked out with LF line endings
so `gofmt` is clean on Windows.

#### Scenario: A package below the floor fails the build
- **WHEN** a package's statement coverage is 89.9%
- **THEN** `coverage-floor.sh` exits non-zero naming the package

### Requirement: The Go module is one of the repository's two implementations
The Go module in `golang/` SHALL be one of the repository's two maintained implementations, with the Java Maven
reactor beside it in `java/`. Go releases SHALL be tagged `golang/vX.Y.Z` and Java releases `vX.Y.Z`, each counting
only the commits that touch its own directory.

#### Scenario: Go and Java sit side by side
- **WHEN** the repository is checked out at `master`
- **THEN** both `golang/go.mod` and `java/pom.xml` exist
- **AND** a Go release is tagged `golang/vX.Y.Z` and a Java release `vX.Y.Z`
