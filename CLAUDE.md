# storage — repository rules

A standalone object-storage library in two maintained languages at behavioural parity. Nothing here may be bent to
suit one consumer: no consumer's domain type appears in any signature. The rules in `.claude/rules/` apply.

## The rule that is not negotiable

**The core stays on the standard library.** Go: package `storage`, plus `golang.org/x/image` for BMP and TIFF.
Java: `storage-core` has no mandatory runtime dependency (Spring is `<optional>`) and asks `javax.imageio` for
dimensions. In both, the port and the key are plain code and upload inspection reads magic bytes by hand. The AWS SDK
lives only in `storage/s3` and `storage-s3`, and a test in each language fails if the core ever reaches it. Adding a
dependency to a core needs a reason in the pull request and in the relevant `docs/specs/` page, measured against "is
this genuinely more than a few hundred lines of well-scoped code?" - not "a library would be more convenient".

## Never, unless explicitly asked

- **Push a tag, or publish.** A merge into master is released by `release.yml` (Java `vX.Y.Z` to Maven Central, Go
  `golang/vX.Y.Z`). A version tag pushed by hand is a release too, and a Maven Central version can never be replaced.
- Set a secret. The release workflow names the ones it reads; the maintainer sets them.

## Architecture

Two implementations of one library. A behaviour change lands in both on one branch, proven by the shared fixtures in
`testdata/`. The Go module lives in `golang/` (`github.com/blagojsk/storage/golang`) and the Maven reactor in `java/`
(`net.simonovski:storage-core` and `storage-s3`, packages `net.simonovski.storage.*`); `docs/`, `scripts/`, `gate.sh`,
`.github/`, `.claude/` and `testdata/` stay at the root. What each part promises is in `docs/specs/`.

```
Go   storage     the port (ObjectStorage, ObjectKey, StoredObject, the errors), upload inspection
                 (UploadRule, UploadInspector, UploadFormat, UploadRejectedError), the two implementations that
                 need nothing (InMemoryObjectStorage, UnavailableObjectStorage), DeleteAfterCommit, and the
                 mode-driven configuration (Mode, Properties, FallbackStorage).
  |
Go   storage/s3  s3.Storage and s3.Config over the AWS SDK for Go v2, and s3.NewFromProperties, which picks S3 when
                 the credentials are set and defers to the core's mode otherwise.

Java storage-core  the same port, key and upload inspection (net.simonovski.storage, .upload), the in-memory and
                   unavailable implementations, AfterCommit (.tx), FallbackStorage, StorageProperties and the
                   Spring autoconfiguration (.spring).
  |
Java storage-s3    S3ObjectStorage and S3Config, the AWS SDK and url-connection-client (the one HTTP client),
                   S3ObjectStorage.fromProperties and its own autoconfiguration, ordered before the core's.
```

The split is about the dependency: a consumer who only wants the port, the key rule and an in-memory implementation
for its own suite should not inherit an S3 client or its CVE feed. An implementation that needs nothing sits beside the
port in the core; one that talks to a store gets its own package and artifact. Each language has one version and one
tag: `storage-core` and `storage-s3` are released together at one version from one commit, as a mismatched pair cannot
be resolved.

## Conventions

- **Errors are values.** Every runtime failure matches `ErrStorage` with `errors.Is` and one narrower sentinel; the
  typed error carries the facts (`Key`, `StatusCode`, `Reason`). A bad key or argument is not a storage error.
- A doc comment on every exported name.
- A new rule or invariant found while making a change goes in the relevant `docs/specs/` page in the same commit.

## Testing

Every recognised format is tested from REAL bytes - encoder-generated for PNG, JPEG, GIF, BMP and TIFF, hand-written
headers for the rest. A sniffer tested against the constants it was written from tests nothing. Fixtures live in the
root `testdata/` and both suites read them: key validation (`object-keys.json`), upload inspection (`uploads.json`,
`uploads/`) and the mode matrix (`modes.json`) are stated once, with the exact message. A branch changes the fixture
and both languages together. Fixtures are synthetic.

## Releases

Each language is versioned on its own from the conventional commits that touch its directory (`scripts/next-version.sh
--prefix v --path java`, `--prefix golang/v --path golang`). A push to master tags and releases a language once it has a
first tag; the first tag of each is pushed by hand, so the repository is pushed without tags. Maven Central refuses to
overwrite a version, so the workflow first checks which of `storage`, `storage-core` and `storage-s3` have it: none,
deploy; all, skip the deploy and cut the GitHub release only (the safe re-run); some, fail as partially published. A
broken release needs the next version: a releasable commit under `java/`, or a `Release-As: vX.Y.Z` footer on a
commit under `java/` (`golang/vX.Y.Z` under `golang/`).

## Build

```bash
# every gate, in the background; read its exit code
mkdir -p logs && ./gate.sh > logs/check.log 2>&1
```
