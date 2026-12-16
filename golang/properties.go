package storage

import (
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

// Mode is what an application without storage credentials should do.
//
// The one design point this library carries as a MODE, because its consumers genuinely disagree and
// both are right about their own product. Neither is the default in any moral sense; the default
// (ModeRequired, the zero value) is only the safer one to be wrong about.
type Mode int

const (
	// ModeRequired: no credentials means the application does not start.
	//
	// For a product where every image lives in the bucket: a deployment without one has no photo on
	// any listing and no logo on any agency - broken rather than reduced. A misconfiguration, and
	// the cheapest place to find one is at startup.
	//
	// The default, because being wrong this way is a failure at deploy time with a message naming
	// the missing properties, and being wrong the other way is a feature that quietly does not work.
	ModeRequired Mode = iota

	// ModeOptional: no credentials means an UnavailableObjectStorage, and every storage call
	// refuses at request time.
	//
	// For a product where the asset is decorative - a tenant with no logo is an ordinary tenant. A
	// developer, CI and the integration tier then all run with no bucket and no setup, and the only
	// thing that does not work is uploading one.
	//
	// Revisit it when that stops being true. Once something the product cannot render without lives
	// in the bucket, this mode turns a misconfiguration into a feature that silently does not work,
	// which is exactly what ModeRequired exists to prevent.
	ModeOptional
)

// ParseMode reads "required" or "optional", in any case.
func ParseMode(value string) (Mode, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "required":
		return ModeRequired, nil
	case "optional":
		return ModeOptional, nil
	}
	return ModeRequired, invalidArgument("storage.mode must be required or optional, was: %q", value)
}

// String is the mode's property spelling.
func (m Mode) String() string {
	if m == ModeOptional {
		return "optional"
	}
	return "required"
}

// S3Properties is storage.s3.* - the coordinates of an S3-compatible store.
//
// Nothing here has a vendor default. Not the endpoint, not the region, not the bucket. A library
// that defaulted them would let a deployment that forgot one still start, sign requests for
// somewhere nobody chose, and fail with an authentication error a long way from the cause. The
// exceptions are PresignTTL, where short is safe and long is not, and PathStyle, where the answer
// that works with real providers is the false one.
type S3Properties struct {
	// Endpoint is the service endpoint, with its scheme. Location-bound on most providers, and the
	// region is then the same location code - Hetzner's are https://nbg1.your-objectstorage.com with
	// nbg1 (also fsn1, hel1).
	Endpoint string

	// Region is the signing region. An S3 signature covers it, so a wrong one fails at the store.
	Region string

	// Bucket is created and configured BY HAND, and expected to exist already. This library writes
	// keys beneath it and never creates, configures or deletes a bucket - that includes its CORS
	// policy, which a browser needs before a presigned read works at all.
	Bucket string

	// AccessKey presence selects S3. Never logged.
	AccessKey string

	// SecretKey is never logged.
	SecretKey string

	// PresignTTL is how long a presigned read stays valid when a caller does not name a lifetime.
	//
	// Short on purpose, and the one default here that is a judgment rather than a blank: for its
	// lifetime that URL is a bearer token, and whoever holds it fetches the object with no session
	// and no ownership check.
	PresignTTL time.Duration

	// PathStyle selects path-style addressing (endpoint/bucket/key) instead of virtual-hosted
	// (bucket.endpoint/key).
	//
	// False, because Hetzner - and AWS itself, which has deprecated path-style - requires
	// virtual-hosted for presigned URLs to work at all. It exists as a switch for MinIO, which is the
	// obvious thing to develop against and which requires the opposite.
	PathStyle bool
}

// Properties is the whole storage.* namespace, in one struct.
//
// Including the S3 keys, which nothing in THIS package reads - the s3 package does. Splitting them
// across the two packages would be tidier internally and worse for the only person who matters here:
// an operator setting environment variables should not have to know which package owns which key.
//
// The environment spelling is the obvious one: STORAGE_MODE, STORAGE_S3_ENDPOINT, STORAGE_S3_REGION,
// STORAGE_S3_BUCKET, STORAGE_S3_ACCESS_KEY, STORAGE_S3_SECRET_KEY, STORAGE_S3_PRESIGN_TTL,
// STORAGE_S3_PATH_STYLE (see PropertiesFromEnv).
type Properties struct {
	// Mode is what to do with no credentials.
	Mode Mode
	S3   S3Properties
}

// DefaultPresignTTL is the presigned-read lifetime when none is configured.
const DefaultPresignTTL = 15 * time.Minute

// DefaultProperties is what an empty configuration means: ModeRequired, no credentials, a fifteen
// minute presign lifetime and virtual-hosted addressing.
func DefaultProperties() Properties {
	return Properties{Mode: ModeRequired, S3: S3Properties{PresignTTL: DefaultPresignTTL}}
}

// Configured reports whether object storage is usable. The credentials, and nothing else, decide
// this.
//
// Not the bucket or the endpoint, deliberately: a deployment that named a bucket and forgot the
// secret key has TRIED to configure storage, and the useful failure says which piece is missing
// rather than falling back as though nobody had asked for any. A blank bucket with credentials
// present is refused by the s3 package's Config instead, by name.
func (p Properties) Configured() bool {
	return strings.TrimSpace(p.S3.AccessKey) != "" && strings.TrimSpace(p.S3.SecretKey) != ""
}

// PropertiesFromEnv binds the STORAGE_* variables through lookup (os.LookupEnv, or a map's getter
// in a test). A variable that is unset OR EMPTY keeps its default: deployments routinely write
// `STORAGE_S3_ACCESS_KEY=${STORAGE_S3_ACCESS_KEY:-}` so an unset variable has a blank default, and
// present-and-empty must mean exactly what absent means.
func PropertiesFromEnv(lookup func(string) (string, bool)) (Properties, error) {
	props := DefaultProperties()
	get := func(name string) string {
		value, _ := lookup(name)
		return value
	}
	if value := get("STORAGE_MODE"); strings.TrimSpace(value) != "" {
		mode, err := ParseMode(value)
		if err != nil {
			return Properties{}, err
		}
		props.Mode = mode
	}
	props.S3.Endpoint = get("STORAGE_S3_ENDPOINT")
	props.S3.Region = get("STORAGE_S3_REGION")
	props.S3.Bucket = get("STORAGE_S3_BUCKET")
	props.S3.AccessKey = get("STORAGE_S3_ACCESS_KEY")
	props.S3.SecretKey = get("STORAGE_S3_SECRET_KEY")
	if value := strings.TrimSpace(get("STORAGE_S3_PRESIGN_TTL")); value != "" {
		ttl, err := parseDuration(value)
		if err != nil {
			return Properties{}, invalidArgument("STORAGE_S3_PRESIGN_TTL: %v", err)
		}
		props.S3.PresignTTL = ttl
	}
	if value := strings.TrimSpace(get("STORAGE_S3_PATH_STYLE")); value != "" {
		pathStyle, err := strconv.ParseBool(strings.ToLower(value))
		if err != nil {
			return Properties{}, invalidArgument("STORAGE_S3_PATH_STYLE must be true or false, was: %q", value)
		}
		props.S3.PathStyle = pathStyle
	}
	return props, nil
}

// FallbackStorage decides what to do when no real ObjectStorage could be built.
//
// Order of preference, highest first, as the caller applies it:
//
//  1. an ObjectStorage the consumer built themselves - always wins, and never reaches this;
//  2. the s3 package's NewFromProperties, if the access key and secret key are set;
//  3. whatever the mode says to do about having neither, which is this function.
//
// That last step is the whole decision, and it is a MODE rather than a default because two
// consumers of this library disagree about it and both are right - see Mode. In ModeRequired it
// returns a *StorageUnavailableError, which a caller returns from its startup so the application
// never comes up and no request is served: a deployment whose every image lives in the bucket is
// broken without one, and finding out at startup costs a failed deploy instead of a page of broken
// images. In ModeOptional it logs a warning and returns an UnavailableObjectStorage carrying the
// same message.
//
// Credentials set while only this package is in play means the caller never reached the s3 package,
// and it is treated as the same failure as having no credentials, with a message that says so - a
// half-configuration deserves a sentence naming the missing half, not a silent fallback. The
// credentials, not a property being present, decide whether they are set: see Properties.Configured.
func FallbackStorage(props Properties, logger *slog.Logger) (ObjectStorage, error) {
	problem := describeWhatIsMissing(props)
	if props.Mode == ModeRequired {
		return nil, NewStorageUnavailableError(problem, nil)
	}
	if logger == nil {
		logger = slog.Default()
	}
	logger.Warn(problem)
	return NewUnavailableObjectStorageWithMessage(problem), nil
}

// describeWhatIsMissing tells apart the two ways of getting to a fallback, which are not equally
// intentional: one operator forgot to configure anything, the other configured everything and left
// out a dependency.
func describeWhatIsMissing(props Properties) string {
	if props.Configured() {
		return "Object storage credentials are set but no ObjectStorage could be built. Build it with" +
			" NewFromProperties from the github.com/blagojsk/storage/golang/s3 package -" +
			" the S3 adapter lives in its own package."
	}
	return "Object storage is not configured. Set storage.s3.access-key and" +
		" storage.s3.secret-key (STORAGE_S3_ACCESS_KEY and STORAGE_S3_SECRET_KEY), along" +
		" with storage.s3.endpoint, storage.s3.region and storage.s3.bucket. The bucket" +
		" must already exist; this library never creates one."
}

// parseDuration reads what Spring's duration binding reads: Go's own "15m" / "2h30m" form, and the
// ISO-8601 time form "PT15M" / "PT1H30M" / "PT0.5S" that Java's Duration.parse accepts.
func parseDuration(value string) (time.Duration, error) {
	if d, err := time.ParseDuration(value); err == nil {
		return d, nil
	}
	upper := strings.ToUpper(value)
	if !strings.HasPrefix(upper, "PT") || len(upper) == 2 {
		return 0, fmt.Errorf("%q is not a duration (use 15m, 2h or PT15M)", value)
	}
	var total float64
	number := ""
	for _, c := range upper[2:] {
		switch {
		case c >= '0' && c <= '9' || c == '.':
			number += string(c)
		case c == 'H' || c == 'M' || c == 'S':
			n, err := strconv.ParseFloat(number, 64)
			if err != nil {
				return 0, fmt.Errorf("%q is not a duration (use 15m, 2h or PT15M)", value)
			}
			total += n * map[rune]float64{'H': 3600, 'M': 60, 'S': 1}[c]
			number = ""
		default:
			return 0, fmt.Errorf("%q is not a duration (use 15m, 2h or PT15M)", value)
		}
	}
	if number != "" {
		return 0, fmt.Errorf("%q is not a duration (use 15m, 2h or PT15M)", value)
	}
	return time.Duration(total * float64(time.Second)), nil
}
