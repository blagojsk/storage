// Package s3 is the S3 adapter for the storage package: an ObjectStorage against any S3-compatible
// service (Hetzner, MinIO, AWS), over the AWS SDK for Go v2.
//
// The SDK is the SigV4 protocol client, not a commitment to AWS - see Config.Endpoint. This package
// writes keys beneath a bucket that already exists and nothing else: it never creates, configures
// or deletes a bucket, and that includes its CORS policy.
package s3

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	storage "github.com/blagojsk/storage/golang"
)

// Config is what Storage needs to reach an S3-compatible store: where it is, which bucket, and a
// credential. Build one with NewConfig and refine it with WithPresignTTL and WithPathStyle; every
// method returns a new Config, and the fields are only readable through accessors, so a validated
// Config stays valid.
//
// The secret key must never be logged. Unlike its Java counterpart, which prints it from the
// record-generated toString, this type redacts it from String and GoString - but callers should
// still not log the object.
//
// Endpoint is what makes this vendor-neutral: the SDK is the SigV4 protocol client and not a
// commitment to AWS, and everything about which store is actually reached is decided by this one
// field. The same code reaches Hetzner, MinIO, or any other S3-compatible service.
//
// PathStyle defaults to false because Hetzner - and AWS itself, which has deprecated path-style
// addressing - requires virtual-hosted addressing for a presigned URL to work at all. It exists as a
// switch for MinIO, which is the obvious thing to develop against locally and which requires the
// opposite.
type Config struct {
	endpoint   *url.URL
	region     string
	bucket     string
	accessKey  string
	secretKey  string
	presignTTL time.Duration
	pathStyle  bool
}

// NewConfig is the minimum a config needs; the presign lifetime (fifteen minutes) and addressing
// style (virtual-hosted) take their defaults.
//
//   - endpoint is the service endpoint, with its scheme; required.
//   - region is the signing region; required. An S3 signature covers it, so a wrong one fails at the
//     store rather than reaching a different one.
//   - bucket is the bucket this config writes beneath; required, and expected to already exist -
//     this library never creates one. A blank bucket fails HERE, by name, rather than as a 403 the
//     first time a request reaches the store: the two are indistinguishable at the call site, and
//     only this constructor knows which field was left empty.
//   - accessKey and secretKey are required; the secret is never logged.
func NewConfig(endpoint *url.URL, region, bucket, accessKey, secretKey string) (Config, error) {
	if endpoint == nil {
		return Config{}, invalid("endpoint must not be null")
	}
	for _, field := range []struct{ name, value string }{
		{"region", region}, {"bucket", bucket}, {"accessKey", accessKey}, {"secretKey", secretKey},
	} {
		if strings.TrimSpace(field.value) == "" {
			return Config{}, invalid("%s must not be blank", field.name)
		}
	}
	return Config{
		endpoint:   endpoint,
		region:     region,
		bucket:     bucket,
		accessKey:  accessKey,
		secretKey:  secretKey,
		presignTTL: storage.DefaultPresignTTL,
	}, nil
}

// WithPresignTTL replaces how long a presigned read stays valid when a caller does not name a
// lifetime; it must be positive.
func (c Config) WithPresignTTL(ttl time.Duration) (Config, error) {
	if ttl <= 0 {
		return Config{}, invalid("presignTtl must be positive, was: %s", ttl)
	}
	c.presignTTL = ttl
	return c, nil
}

// WithPathStyle selects path-style addressing (endpoint/bucket/key) instead of virtual-hosted
// (bucket.endpoint/key).
func (c Config) WithPathStyle(pathStyle bool) Config {
	c.pathStyle = pathStyle
	return c
}

// Endpoint is the service endpoint, with its scheme.
func (c Config) Endpoint() *url.URL { return c.endpoint }

// Region is the signing region.
func (c Config) Region() string { return c.region }

// Bucket is the bucket keys are written beneath.
func (c Config) Bucket() string { return c.bucket }

// AccessKey is the access key id.
func (c Config) AccessKey() string { return c.accessKey }

// SecretKey is the secret access key. Never log it.
func (c Config) SecretKey() string { return c.secretKey }

// PresignTTL is how long a presigned read stays valid when a caller does not name a lifetime.
func (c Config) PresignTTL() time.Duration { return c.presignTTL }

// PathStyle reports whether addressing is path-style.
func (c Config) PathStyle() bool { return c.pathStyle }

// String describes the config without its secret key.
func (c Config) String() string {
	return fmt.Sprintf("Config[endpoint=%s, region=%s, bucket=%s, accessKey=%s, secretKey=<redacted>, presignTTL=%s, pathStyle=%t]",
		c.endpoint, c.region, c.bucket, c.accessKey, c.presignTTL, c.pathStyle)
}

// GoString keeps %#v from printing the secret key either.
func (c Config) GoString() string { return c.String() }

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", storage.ErrInvalidArgument, fmt.Sprintf(format, args...))
}
