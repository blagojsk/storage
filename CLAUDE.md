# storage — repository rules

A standalone object-storage library in two maintained languages at behavioural parity. Nothing here may be bent to
suit one consumer: no consumer's domain type appears in any signature.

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
`.github/` and `testdata/` stay at the root. What each part promises is in `docs/specs/`.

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

## Before a commit

```bash
# every gate, in the background; read its exit code
mkdir -p logs && ./gate.sh > logs/check.log 2>&1
```

- **`./gate.sh --quick`** is the part without the long tests: formatting, vet, staticcheck, shellcheck and actionlint,
  the tests of the release and gate scripts, and lines of at most 120 characters in what a branch adds.
- **The heavy part** is the Go tests with the race detector, `mvn verify` over the whole reactor and govulncheck. It
  waits for the machine's one lock (`scripts/gate-lock.sh`). Never two gates or Maven builds in one tree; read their own
  exit code. `scripts/gate-run.sh <repo> <branch>` runs a pushed branch's gate in a fresh worktree and keeps its log in
  `$HOME/.local/state/gate/gate-logs`.
- It needs JDK 25, found through `/usr/libexec/java_home`, a C toolchain, for the race detector, and shellcheck and
  actionlint. Maven run by hand needs `JAVA_HOME` at JDK 25 and builds the whole reactor: never `-pl` without `-am`.
- **Floors, which only go up**: Go 90% of statements per package (`golang/scripts/coverage-floor.sh`); Java 90% of lines
  and 80% of branches per module. A changed gate or floor is first seen failing on a deliberate violation.
- staticcheck and govulncheck run at pinned versions through `go run`, never from `go.mod`.
- A test asserts the wire, never a round trip.
- Secrets are compared in constant time (`hmac.Equal`, `crypto/subtle`, `MessageDigest.isEqual`), never with `==`.
- Java here is plain: records, `final` parameters, no Lombok. An autoconfiguration switches on a bound property being
  non-blank, never on `@ConditionalOnProperty`, which counts a present but empty property as set.

## From a branch to master

- Branch from master, with a pull request. Merge master in; never rebase or force-push. Conventional commits. No commit,
  pull request or file credits a tool. New behaviour comes with a test that fails without it. A slow or flaky test is
  fixed at its cause, never skipped or given a longer timeout. A comment gives only a reason that is not obvious, an
  invariant or a workaround.
- **Every pull request is reviewed by someone other than its author**, each finding is checked against the code before
  it is fixed or rejected, and the fixes are confirmed.
- **It merges only on the maintainer's explicit approval, for that branch at that commit**, once the gate passed there
  with current master in it and the review's findings are addressed, as a merge commit. A check that could not run has
  failed: name it when you ask.
- **GitHub runs only its security checks** (code and secret scanning, `dependency-review.yml`) and the release. They
  must have passed at that commit too, or the maintainer names and accepts what they found: read them before you ask,
  and name any that failed or still runs. Dependency review sees only a version that a `pom.xml` or `go.mod` states for
  the package itself: not what a package brings along, not what an imported BOM sets, not an action (ours are pinned by
  commit), and no tool of `gate.sh`.
- GitHub opens a pull request by itself for a package with a known vulnerability. Its commit is a `build`, which
  releases nothing, so the raise ships with the next release. Where users cannot wait, raise it on a branch of our own
  as `fix(java)` or `fix(golang)` and close GitHub's. Every other dependency is raised by hand.
- Never commit or print a secret, an `.env` file, a database dump or personal data.

## Releases

Each language is versioned on its own from the conventional commits that touch its directory
(`scripts/next-version.sh --prefix v --path java`, `--prefix golang/v --path golang`). A push to master tags and
releases a language once it has a first tag; the first tag of each is pushed by hand, so the repository is pushed
without tags. Maven Central refuses to overwrite a version, so the workflow first checks which of `storage`,
`storage-core` and `storage-s3` have it: none, deploy; all, skip the deploy and cut the GitHub release only (the safe
re-run); some, fail as partially published. A broken release needs the next version: a releasable commit under `java/`,
or a `Release-As: vX.Y.Z` footer on a commit under `java/` (`golang/vX.Y.Z` under `golang/`). The release build runs no
tests, since the gate ran before the merge, and only it uses the Maven profile `release`, which signs and publishes. A
failed release is run again, never tagged again. Below 1.0.0 a breaking change raises the minor, and a `!` on a ci,
docs, chore, test, style or build commit raises nothing.
