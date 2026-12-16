package s3_test

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	storage "github.com/blagojsk/storage/golang"
	"github.com/blagojsk/storage/golang/s3"
)

var endpoint = mustURL("https://nbg1.your-objectstorage.com")

func mustURL(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil {
		panic(err)
	}
	return u
}

func TestNewConfigBuildsAConfigWithDefaults(t *testing.T) {
	config, err := s3.NewConfig(endpoint, "nbg1", "sample-photos", "AK", "SECRET")
	if err != nil {
		t.Fatal(err)
	}

	if config.Endpoint() != endpoint || config.Region() != "nbg1" || config.Bucket() != "sample-photos" ||
		config.AccessKey() != "AK" || config.SecretKey() != "SECRET" {
		t.Errorf("got %v", config)
	}
	if config.PresignTTL() != 15*time.Minute {
		t.Errorf("presign ttl %s", config.PresignTTL())
	}
	if config.PathStyle() {
		t.Error("path-style by default")
	}
}

func TestNewConfigRequiredFields(t *testing.T) {
	t.Run("endpoint must not be nil", func(t *testing.T) {
		_, err := s3.NewConfig(nil, "nbg1", "bucket", "AK", "SECRET")
		if !errors.Is(err, storage.ErrInvalidArgument) || !strings.Contains(err.Error(), "endpoint") {
			t.Errorf("got %v", err)
		}
	})

	// A blank field fails BY NAME, distinct from the others, since all four look identical as an
	// invalid-argument error unless the message says which field was empty.
	for _, field := range []string{"region", "bucket", "accessKey", "secretKey"} {
		for _, blank := range []string{"", "   "} {
			t.Run(fmt.Sprintf("%s must not be blank (%q)", field, blank), func(t *testing.T) {
				values := map[string]string{"region": "nbg1", "bucket": "bucket", "accessKey": "AK", "secretKey": "SECRET"}
				values[field] = blank

				_, err := s3.NewConfig(endpoint, values["region"], values["bucket"], values["accessKey"], values["secretKey"])

				if !errors.Is(err, storage.ErrInvalidArgument) || !strings.Contains(err.Error(), field) {
					t.Errorf("got %v", err)
				}
			})
		}
	}
}

func TestConfigPresignTTL(t *testing.T) {
	base, _ := s3.NewConfig(endpoint, "nbg1", "bucket", "AK", "SECRET")

	t.Run("must be positive", func(t *testing.T) {
		for _, ttl := range []time.Duration{0, -time.Second} {
			_, err := base.WithPresignTTL(ttl)
			if !errors.Is(err, storage.ErrInvalidArgument) || !strings.Contains(err.Error(), "presignTtl") {
				t.Errorf("%s: got %v", ttl, err)
			}
		}
	})

	t.Run("WithPresignTTL replaces only that field", func(t *testing.T) {
		config, err := base.WithPresignTTL(time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		if config.PresignTTL() != time.Hour || config.Bucket() != "bucket" || config.PathStyle() {
			t.Errorf("got %v", config)
		}
		if base.PresignTTL() != 15*time.Minute {
			t.Error("the receiver was changed: a Config is a value")
		}
	})
}

func TestConfigWithPathStyleReplacesOnlyThatField(t *testing.T) {
	base, _ := s3.NewConfig(endpoint, "nbg1", "bucket", "AK", "SECRET")

	config := base.WithPathStyle(true)

	if !config.PathStyle() || config.Bucket() != "bucket" || config.PresignTTL() != 15*time.Minute {
		t.Errorf("got %v", config)
	}
	if base.PathStyle() {
		t.Error("the receiver was changed: a Config is a value")
	}
}

func TestConfigNeverPrintsTheSecretKey(t *testing.T) {
	config, _ := s3.NewConfig(endpoint, "nbg1", "bucket", "AK", "TOP-SECRET-VALUE")

	for _, formatted := range []string{
		config.String(), fmt.Sprintf("%v", config), fmt.Sprintf("%+v", config), fmt.Sprintf("%#v", config),
	} {
		if strings.Contains(formatted, "TOP-SECRET-VALUE") {
			t.Errorf("%q leaks the secret key", formatted)
		}
	}
	if !strings.Contains(config.String(), "bucket=bucket") {
		t.Errorf("the description should still say which bucket: %q", config.String())
	}
}
