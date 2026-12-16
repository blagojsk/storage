package s3

import (
	"log/slog"
	"net/url"
	"strings"

	storage "github.com/blagojsk/storage/golang"
)

// NewFromProperties builds the ObjectStorage the properties describe. It is the Go counterpart of
// the Java autoconfiguration pair, and applies the same order of preference:
//
//  1. an ObjectStorage the consumer built themselves always wins - that is a decision at the call
//     site, so it never reaches this function;
//  2. a Storage, if the access key and secret key are both set;
//  3. whatever the mode says to do about having neither - see storage.FallbackStorage.
//
// The credentials, and nothing else, decide step 2 (storage.Properties.Configured): a key that is
// present and EMPTY - which is what an unset environment variable looks like after
// `STORAGE_S3_ACCESS_KEY=${STORAGE_S3_ACCESS_KEY:-}` - behaves exactly like an absent one, and a
// blank bucket or endpoint with credentials present is refused by name rather than falling back as
// though nobody had asked for storage.
//
// The returned Storage is also an io.Closer; close it with the application. The password is never
// logged, only which bucket and store came up.
func NewFromProperties(props storage.Properties, logger *slog.Logger, opts ...Option) (storage.ObjectStorage, error) {
	if !props.Configured() {
		return storage.FallbackStorage(props, logger)
	}
	config, err := configFromProperties(props.S3)
	if err != nil {
		return nil, err
	}
	if logger == nil {
		logger = slog.Default()
	}
	// Never the credentials: an operator reading this line needs to know WHICH bucket and store came
	// up, not to see the secret key repeated back in the log a deployment already has.
	addressing := "virtual-hosted"
	if config.PathStyle() {
		addressing = "path-style"
	}
	logger.Info("Object storage configured: bucket " + config.Bucket() + " at " + config.Endpoint().String() +
		" (" + addressing + " addressing)")
	return New(config, opts...)
}

func configFromProperties(p storage.S3Properties) (Config, error) {
	if strings.TrimSpace(p.Endpoint) == "" {
		return Config{}, invalid("endpoint must not be blank")
	}
	endpoint, err := url.Parse(p.Endpoint)
	if err != nil || endpoint.Scheme == "" || endpoint.Host == "" {
		return Config{}, invalid("endpoint must be a URL with a scheme and a host, was: %q", p.Endpoint)
	}
	config, err := NewConfig(endpoint, p.Region, p.Bucket, p.AccessKey, p.SecretKey)
	if err != nil {
		return Config{}, err
	}
	if p.PresignTTL != 0 {
		if config, err = config.WithPresignTTL(p.PresignTTL); err != nil {
			return Config{}, err
		}
	}
	return config.WithPathStyle(p.PathStyle), nil
}
