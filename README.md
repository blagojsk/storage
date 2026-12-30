# storage

A small object-storage library for Go and Java, built to be shared between products that have nothing else
in common.

Its whole idea is a port that knows nothing about your domain: an object is a **key**, some **bytes**
and a **content type**. No `Listing`, no `Organization`, no `Order` appears in any signature here,
and none ever will — that is the mistake this library exists to undo: an S3 client written against one
product's entities cannot be moved to the next.

It also carries the two things that go wrong around object storage and are easy to get wrong the same
way twice: **keys built from filenames**, and **content types taken from whoever uploaded the file**.

**Requires Go 1.27 or newer.** Apache-2.0. Not affiliated with Amazon or Hetzner — the AWS SDK is
used as an S3 *protocol* client, and everything is decided by the endpoint you configure.

## What you get

- **`storage.ObjectStorage`** — seven methods, three implementations:
  - **`s3.Storage`** (package `storage/s3`) — any S3-compatible service: Hetzner, MinIO, AWS.
  - **`storage.InMemoryObjectStorage`** — a safe-for-concurrent-use map, for your own test suite. Its presigned URLs are
    stable and point at a host that must never resolve.
  - **`storage.UnavailableObjectStorage`** — the null object for `optional` mode; every call refuses.
- **`storage.ObjectKey`** — a validated key. No `..` segment, no leading `/`, no backslash, no control
  characters, no empty segment, at most 1024 characters.
- **Upload inspection** — `UploadRule` says what is allowed; `UploadInspector` reads what the bytes
  actually are from their **magic bytes**, proves a raster format actually **decodes** behind a
  megapixel bound that stops a declared bomb before it is decoded, and refuses everything else with a
  reason you can turn into a sentence. HEIC gets its own reason, because it is what an iPhone produces
  by default.
- **`storage.DeleteAfterCommit`** — deletes the object once the transaction that dropped its row has committed.
- **Mode-driven configuration** (`storage.Properties`, `STORAGE_*` environment variables) with two modes: refuse to
  start without storage, or run without it and refuse per call.

Package `storage` needs nothing but the standard library and `golang.org/x/image` (for BMP and TIFF). The AWS SDK is in
the separate package `storage/s3`, which you import only if you talk to a real store.

## Install

```
go get github.com/blagojsk/storage/golang@latest
```

The module lives in the `golang/` directory of the repository, so its tags are `golang/vX.Y.Z`.

```go
import (
    storage "github.com/blagojsk/storage/golang"
    "github.com/blagojsk/storage/golang/s3"
)
```

## Quickstart

```go
endpoint, _ := url.Parse("https://nbg1.your-objectstorage.com")
config, err := s3.NewConfig(endpoint, "nbg1", "my-bucket", os.Getenv("STORAGE_S3_ACCESS_KEY"), os.Getenv("STORAGE_S3_SECRET_KEY"))
if err != nil { /* a blank field is refused by name */ }
config, _ = config.WithPresignTTL(15 * time.Minute)

objects, err := s3.New(config)
if err != nil { /* ... */ }
defer objects.Close()

key := storage.MustJoinObjectKey("organizations", strconv.FormatInt(organizationID, 10), "logo")

err = objects.Put(ctx, key, data, "image/png")
link, err := objects.PresignGet(ctx, key)     // hand link.String() to the browser
```

The bucket must already exist. This library never creates, configures or deletes one.

### What it puts on the wire, and why it is not the SDK's defaults

Two request-shape decisions are made for you, both because "S3-compatible" is a smaller set of
features than S3 itself.

**Virtual-hosted addressing** (`bucket.endpoint/key`). Hetzner — and AWS, which has deprecated
path-style — needs it for a presigned URL to work at all. `Config.WithPathStyle(true)` (`STORAGE_S3_PATH_STYLE`) is
the switch, and MinIO is what it is for.

**No chunked encoding, and a checksum only where the operation requires one.** Left at its defaults the SDK streams a
body as `aws-chunked` with a *trailing* CRC32 — a wire feature an arbitrary S3-compatible store is not guaranteed to
implement, and a store that does not simply refuses the write. Every write here hands the SDK a body whose length is
already known, so the store receives a plain body: the request shape every store this library targets already has to
support. The SDK also adds an `x-id=<Operation>` query parameter, which a store ignores.

Neither is configurable. A store that needs the opposite of either is a store this library has not
met yet, and the fix is a report rather than a property.

## Configuration

`storage.Properties` is the whole `storage.*` namespace. **Nothing has a vendor default** — a library that defaulted an
endpoint would let a deployment that forgot one start anyway and sign requests for somewhere nobody chose.

```go
props, err := storage.PropertiesFromEnv(os.LookupEnv)
if err != nil { /* an unknown mode or a malformed duration is refused, not defaulted */ }

objects, err := s3.NewFromProperties(props, slog.Default())   // see "The two modes"
```

| Property | Environment variable | Default | |
|---|---|---|---|
| `Mode` | `STORAGE_MODE` | `required` | See below. |
| `S3.Endpoint` | `STORAGE_S3_ENDPOINT` | — | With its scheme. Hetzner: `https://nbg1.your-objectstorage.com`. |
| `S3.Region` | `STORAGE_S3_REGION` | — | The signing region. Hetzner's is the location code: `nbg1`, `fsn1`, `hel1`. |
| `S3.Bucket` | `STORAGE_S3_BUCKET` | — | Must already exist. |
| `S3.AccessKey` | `STORAGE_S3_ACCESS_KEY` | — | Presence selects S3. Never logged. |
| `S3.SecretKey` | `STORAGE_S3_SECRET_KEY` | — | Never logged. |
| `S3.PresignTTL` | `STORAGE_S3_PRESIGN_TTL` | `15m` | The lifetime `PresignGet(ctx, key)` uses. `15m` or `PT15M`. Short on purpose — see below. |
| `S3.PathStyle` | `STORAGE_S3_PATH_STYLE` | `false` | Virtual-hosted otherwise. Turn it on for MinIO and nothing else. |

### The two modes

`Mode` is the one design point this library carries as a mode, because its consumers
genuinely disagree and both are right about their own product.

| `STORAGE_MODE` | With credentials | Without credentials |
|---|---|---|
| `required` (default) | `s3.Storage` | **the application does not start** — `NewFromProperties` returns a `*StorageUnavailableError`, naming the missing properties |
| `optional` | `s3.Storage` | `UnavailableObjectStorage`; every call returns a `*StorageUnavailableError`, which you map to a 503 |

Pick `required` when every image in the product lives in the bucket: a deployment without one is
broken rather than reduced, and startup is the cheapest place to find that out. Pick `optional` when
the asset is decorative — a tenant with no logo is an ordinary tenant, and a developer, CI and your
integration tier then all run with no bucket and no setup.

A third option, where an unconfigured application quietly logs and carries on, is deliberately absent. There is no
useful thing to do with bytes nobody stored.

Which `ObjectStorage` you get, highest precedence first:

| Condition | Result |
|---|---|
| you built an `ObjectStorage` yourself | yours — you never call `NewFromProperties` |
| both credentials set (non-blank) | `s3.Storage` |
| `optional` mode | `UnavailableObjectStorage`, with a `WARN` saying which piece is missing |
| `required` mode | an error |

Credentials set while only package `storage` is in play (`storage.FallbackStorage`) is treated as the same failure as
having no credentials at all, with a message naming the `s3` package rather than the missing properties.

**A variable that is set and empty counts as absent.** `STORAGE_S3_ACCESS_KEY=${STORAGE_S3_ACCESS_KEY:-}` is what a
deployment writes so an unset variable has a default, and treating that as configured would select S3 on every machine
that had never configured anything. The failure would then surface as a 403 from the store at the first upload rather
than as anything a reader could see. A blank bucket, region or endpoint *with* credentials is refused by name.

## Upload inspection, worked

You have bytes from a multipart request. You do **not** have a trustworthy content type.

```go
rule, err := storage.UploadRuleOf(
    5*1024*1024, // maxBytes
    32,          // minLongEdge, in pixels
    storage.FormatPNG, storage.FormatJPEG)

inspector := storage.NewUploadInspector(rule) // build ONE, share it
```

Build one and hand the same value to every upload endpoint — and to the test that asserts your
file picker agrees with it. Two copies of the rule is two places for one to drift, and the drift is
invisible until somebody uploads through the door that was not updated.

```go
upload, err := inspector.Inspect(data)
if err == nil {
    err = objects.Put(ctx, key, data, upload.ContentType()) // the SNIFFED type, never the declared one
}
```

`Inspect` either describes the upload or returns an `*UploadRejectedError`, which carries a reason and
the format it actually detected. The message is yours to write — this library ships no product wording:

```go
var rejected *storage.UploadRejectedError
if errors.As(err, &rejected) {
    switch rejected.Reason {
    case storage.ReasonHEICUnsupported:
        return badRequest("iPhone photos need exporting as JPEG first.")
    case storage.ReasonUnsupportedFormat:
        return badRequest("Upload a PNG or a JPEG. That file is a " + rejected.Format.String() + ".")
    case storage.ReasonTooLarge:
        return badRequest("At most 5 MB.")
    case storage.ReasonTooSmall:
        return badRequest("At least 32 pixels on the longest side.")
    case storage.ReasonUnreadable:
        return badRequest("That file is empty.")
    case storage.ReasonUndecodable:
        return badRequest("That file is corrupted — try exporting it again.")
    }
}
```

Three things worth knowing about it:

- **`ReasonHEICUnsupported` is a separate reason from `ReasonUnsupportedFormat`** because HEIC is what an
  iPhone produces by *default*. It will be tried, by people with no idea their camera does anything
  unusual, and the only useful message names the format and says to export as a JPEG. "Unsupported
  file type" sends that person back to try the same photo again.
- **Dimensions that cannot be read pass the minimum-size check — and skip decoding too.** The format
  check has already established what the file is. `ReasonTooSmall` is only ever raised on a dimension actually read,
  and the same gate covers the checks below: a format with no decoder here — PDF, WEBP, HEIC, AVIF — is never decoded.
  PNG, JPEG and GIF are decoded by the standard library; BMP and TIFF by `golang.org/x/image`.
- **`Inspect` proves the bytes decode, not just that the header looks right.** A file can carry a
  perfectly valid PNG signature and header — even a correct width and height — while its compressed
  pixel data is garbage: a browser renders that as a broken image after it is already stored,
  `naturalWidth` zero, nothing left to repair it from. Once the size, format, dimension and megapixel
  checks below have passed, `Inspect` decodes the same bytes; any error from the decoder is
  `ReasonUndecodable`, and the object is never written.

**The order matters, and the megapixel bound exists because of it.** Dimensions are read from the
HEADER, which only has to be parsed enough to answer width and height — a hundred-byte file can declare
100000×100000 without anything checking it is telling the truth. Handing that straight to a decoder, which allocates
a buffer for the pixels it is told about, is the decompression bomb an upload endpoint must not be open to. So the
checks run **size → format → dimensions/minimum edge → megapixel bound → decode**: `UploadRule.MaxDecodedPixels()`
(`50_000_000` by default — comfortably above any real photo) is checked against the DECLARED `width × height` before
anything decodes, and a header over the bound is `ReasonTooLarge` naming pixels, not bytes. Set a different bound with
`NewUploadRule`; `UploadRuleOf` keeps the default.

```go
rule, err := storage.NewUploadRule([]storage.UploadFormat{storage.FormatPNG, storage.FormatJPEG}, 5*1024*1024, 32, 20_000_000)
```

## Three rules for whoever uses this

They are not enforced by the compiler, and each of them has been got wrong in a real product.

**1. Build keys from ids you own. Never from an uploaded filename.** A filename is user input: a path
traversal and a collision at once, since two people uploading `roof.jpg` overwrite each other, and
one uploading `../../other-tenant/logo` writes outside their own prefix. `ObjectKey` refuses the
shapes that make traversal possible, but that is a *backstop* — the rule is what you compose the key
from.

```go
storage.JoinObjectKey("listings", listingID, uuid.NewString())   // recorded on the row
storage.JoinObjectKey("organizations", organizationID, "logo")   // derived from the id
```

Derive from the **id**, never a name: a rename would orphan every object written under the old one.
And note what deriving costs — a derived key **overwrites**, so a URL already issued resolves to the
new object. Right for a logo. Wrong for a photo, which is why a listing photo gets a fresh UUID and
its key recorded on its row: a derived key would make two photos on a listing one photo.

**2. Never trust the declared content type.** `UploadInspector` returns the one to store. There is no
method that takes the caller's, and there will not be. A HEIC announced as `image/png` passes a
declared check, is stored, is served back as a PNG, and is rendered by nothing — a silent failure
that surfaces much later as a page whose images are blank for everybody.

**3. Delete the row first, the object after the commit.**

```go
synchronization := storage.NewSynchronization()
ctx = storage.ContextWithSynchronization(ctx, synchronization)

tx, _ := db.BeginTx(ctx, nil)
_, _ = tx.ExecContext(ctx, `DELETE FROM listing_photos WHERE id = $1`, photoID)
_ = storage.DeleteAfterCommit(ctx, objects, key)    // registered, not run

if err := tx.Commit(); err != nil {
    synchronization.Rollback()                      // never deletes
    return err
}
synchronization.Commit()                            // now the object goes
```

This way a failed delete leaks an unreferenced object, which costs storage. The other way round
leaves a live row pointing at bytes that are gone — a broken image on a page, with nothing left to
repair it from. `DeleteAfterCommit` deletes immediately when the context carries no `Synchronization`, does nothing on
rollback, and logs rather than returns an error if the delete fails after the commit: your work already
succeeded, and failing the request would report a problem the caller cannot act on.

## And one operational rule

**Bucket CORS is hand-applied, once per environment, and you must read it back.**

A browser will not fetch a presigned URL cross-origin without it, and this library never touches
bucket configuration — a library that created a policy on demand would turn a typo in a bucket name
into a new, empty, silently-wrong bucket.

```bash
aws s3api put-bucket-cors --bucket my-bucket --endpoint-url https://nbg1.your-objectstorage.com \
  --cors-configuration '{"CORSRules":[{
      "AllowedOrigins":["https://example.com"],
      "AllowedMethods":["GET","HEAD"],
      "AllowedHeaders":["*"],
      "MaxAgeSeconds":3000}]}'

# Then, always:
aws s3api get-bucket-cors --bucket my-bucket --endpoint-url https://nbg1.your-objectstorage.com
```

**Read it back.** A policy that failed to apply looks exactly like one that was never set: the same
absent header, the same browser error, and nothing in the response to the `put` that says which
happened. `GET` and `HEAD` only — writes go through your server, which is the whole reason writes are
not presigned.

## Presigned URLs are bearer tokens

`PresignGet` mints a URL carrying its own signature. For its lifetime, **anyone holding it reads that
object with no session and no ownership check**. Mint one only after those checks have passed, keep
the ttl short, and do not log one or put one in a URL that gets stored. That is the whole of the
protection, and it is why the default lifetime here is fifteen minutes rather than a day.

The one thing it buys is worth the care: a public page renders every image straight from the bucket,
with no token and nothing proxied through your API.

## Failure: it returns, and you decide

Every runtime failure matches `storage.ErrStorage` with `errors.Is`, and one of the narrower sentinels.

| Error | Sentinel | Means |
|---|---|---|
| `*StorageUnavailableError` | `ErrStorageUnavailable` | nothing is configured, or the store could not be reached. In `required` mode this is a startup failure; in `optional` mode it is every call. |
| `*ObjectNotFoundError` | `ErrObjectNotFound` | nothing is stored under that key. Usually a fault: the object outlives the row by construction, so a pointer with nothing behind it means the two stores have drifted. |
| `*StorageAccessError` | `ErrStorageAccess` | the store answered and refused. `StatusCode` and `ErrorCode` carry its own words for it. |
| `*UploadRejectedError` | `ErrUploadRejected` | an upload was refused before it reached the store. `Reason` and `Format`; the only one here an end user caused and can fix. |

A bad key (`ErrInvalidKey`) or argument (`ErrInvalidArgument`) is a programming error and does not match `ErrStorage`.

A 403 is worth reading twice: it is what **both** a bad secret key and a missing bucket produce,
because the store will not confirm a bucket's existence to a caller it has not authenticated.

## Testing your own code

`InMemoryObjectStorage` is the double. Your real handlers, real services and real database run
against it with no bucket and no network.

```go
objects := storage.NewInMemoryObjectStorage()

logoService.Upload(ctx, objects, organizationID, pngBytes)

keys := objects.Keys() // [organizations/17/logo]
stored, _ := objects.Get(ctx, storage.MustObjectKey("organizations/17/logo"))
stored.ContentType() // "image/png"
```

Its presigned URL is **stable** for a given key and ttl, so you can assert on the whole thing — a
real signature is not stable, which is why nothing should assert on one. It points at
`https://storage.invalid`, a host that must never resolve, so a test that accidentally follows one
fails instead of reaching something.

Call `Clear()` between tests that share one instance, or one test's bytes are visible to the next.

What it deliberately cannot prove: that a presigned URL a real store mints actually works, or that
the bucket's CORS policy is set. Neither is assertable without the real service, and both belong to
the by-hand setup rather than to the code.

What each part promises, with the scenarios that prove it, is in [docs/](docs/README.md).

## Non-goals

Each is a decision, not an oversight.

- **No bucket creation, configuration or deletion.** Including CORS and lifecycle rules.
- **No streaming reads or multipart uploads.** `Get` holds the whole object; every consumer's largest
  is a photo.
- **No `List(prefix)`, no server-side copy.** Nothing needs them yet.
- **No second provider.** Every consumer so far speaks S3, and an adapter with no consumer is an
  untested adapter with a dependency.
- **No retries.** The SDK's own are switched off and a single call is bounded at ten seconds. A
  caller is sitting in a request; whether to try again is its decision, not a library's.
- **No image processing.** No resizing, no re-encoding, no thumbnails. Inspection decodes a raster
  format ONLY to prove it decodes — the decoded image is discarded, never returned, resized or
  re-encoded.

## Java

The same library ships as two Maven artifacts, `net.simonovski:storage-core` and `net.simonovski:storage-s3`,
from `java/`. Java and Go are maintained together at behavioural parity, and versioned separately: Java releases are
`vX.Y.Z` tags, Go releases are `golang/vX.Y.Z`. Requires Java 25 or newer; Spring Boot 4.x is supported and optional.

```xml
<dependency>
    <groupId>net.simonovski</groupId>
    <artifactId>storage-core</artifactId>
    <version>${storage.version}</version>
</dependency>

<!-- Only if you talk to an S3-compatible service. It brings the AWS SDK and exactly one HTTP client. -->
<dependency>
    <groupId>net.simonovski</groupId>
    <artifactId>storage-s3</artifactId>
    <version>${storage.version}</version>
</dependency>
```

Both are on Maven Central; take `storage.version` from the latest `vX.Y.Z` release.

The library logs through the JDK's `System.Logger`. The AWS SDK logs through `slf4j-api`, and your application decides
its version: 1.7 as the SDK brings it, or the 2.0 of Spring Boot. The library's own tests run on 2.0.

With both artifacts on the classpath and `storage.s3.access-key` and `storage.s3.secret-key` set, Spring Boot
autoconfigures an S3 `ObjectStorage` (`storage.s3.endpoint`, `.region`, `.bucket`, `.presign-ttl`, `.path-style`, and
`storage.mode`: `required` or `optional`, with the same meaning as above). Without Spring, build one with
`S3ObjectStorage.fromProperties(StorageProperties)` or `new S3ObjectStorage(S3Config.of(...))`.

## Building

```
cd golang
gofmt -l .                                  # must print nothing
go vet ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
./scripts/coverage-floor.sh                 # go test -race, 90% statement floor per package
go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...
```

For Java, in `java/` with `JAVA_HOME` at JDK 25: `./mvnw -B verify` builds the whole reactor, runs the tests and
enforces JaCoCo at 90% line and 80% branch per module, and `./mvnw spotless:apply` formats. `./gate.sh` runs every
check for both languages.

Go 1.27. The race detector needs cgo (a C compiler); without one, `go test ./...` runs everything but the race check.
**No test reaches a bucket, and none needs Docker or MinIO** — the S3 adapter's wire is asserted against a local
`httptest` server.

## License

Licensed under the Apache License, Version 2.0; see [LICENSE](LICENSE) and [NOTICE](NOTICE).
