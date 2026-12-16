package s3_test

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	storage "github.com/blagojsk/storage/golang"
	"github.com/blagojsk/storage/golang/s3"
)

func slogText(w io.Writer) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

// A real endpoint is never dialled by any of these tests: building the client is pure object
// construction, and only an actual put/get/exists/delete call would open a socket. Present so the
// Config's own validation - endpoint and bucket both required - does not fail before the decision
// under test even runs.
func properties(t *testing.T, overrides map[string]string) storage.Properties {
	t.Helper()
	values := map[string]string{
		"STORAGE_S3_ENDPOINT":   "http://localhost:1",
		"STORAGE_S3_REGION":     "eu-central-1",
		"STORAGE_S3_BUCKET":     "sample-photos",
		"STORAGE_S3_ACCESS_KEY": "AKIAEXAMPLE",
		"STORAGE_S3_SECRET_KEY": "secret",
	}
	for name, value := range overrides {
		values[name] = value
	}
	props, err := storage.PropertiesFromEnv(func(name string) (string, bool) {
		value, ok := values[name]
		return value, ok
	})
	if err != nil {
		t.Fatal(err)
	}
	return props
}

func TestNewFromPropertiesWithCredentialsSelectsS3(t *testing.T) {
	var logged bytes.Buffer

	built, err := s3.NewFromProperties(properties(t, nil), slogText(&logged))
	if err != nil {
		t.Fatal(err)
	}

	store, ok := built.(*s3.Storage)
	if !ok {
		t.Fatalf("got %T", built)
	}
	_ = store.Close()
	// Never the credentials: which bucket and store came up, not the secret key.
	if !strings.Contains(logged.String(), "bucket sample-photos at http://localhost:1 (virtual-hosted addressing)") {
		t.Errorf("log %q", logged.String())
	}
	if strings.Contains(logged.String(), "secret") && strings.Contains(logged.String(), "secret_key") {
		t.Errorf("the log mentions the secret key: %q", logged.String())
	}
}

func TestNewFromPropertiesPassesPathStyleAndPresignTTLThrough(t *testing.T) {
	var logged bytes.Buffer
	props := properties(t, map[string]string{"STORAGE_S3_PATH_STYLE": "true", "STORAGE_S3_PRESIGN_TTL": "1h"})

	built, err := s3.NewFromProperties(props, slogText(&logged))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = built.(*s3.Storage).Close() }()

	if !strings.Contains(logged.String(), "path-style addressing") {
		t.Errorf("log %q", logged.String())
	}
	u, err := built.PresignGet(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	if u.Path != "/sample-photos/"+keyValue || queryParams(t, u).Get("X-Amz-Expires") != "3600" {
		t.Errorf("got %s", u)
	}
}

func TestNewFromPropertiesWithoutCredentialsDefersToTheModeDrivenFallback(t *testing.T) {
	absent := map[string]string{"STORAGE_S3_ACCESS_KEY": "", "STORAGE_S3_SECRET_KEY": ""}

	t.Run("optional mode: the core UnavailableObjectStorage", func(t *testing.T) {
		props := properties(t, map[string]string{"STORAGE_MODE": "optional", "STORAGE_S3_ACCESS_KEY": "", "STORAGE_S3_SECRET_KEY": ""})
		var logged bytes.Buffer

		built, err := s3.NewFromProperties(props, slogText(&logged))
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := built.(*storage.UnavailableObjectStorage); !ok {
			t.Errorf("got %T", built)
		}
	})

	t.Run("required mode: fails, naming both properties", func(t *testing.T) {
		built, err := s3.NewFromProperties(properties(t, absent), nil)
		var unavailable *storage.StorageUnavailableError
		if !errors.As(err, &unavailable) || built != nil ||
			!strings.Contains(err.Error(), "storage.s3.access-key") || !strings.Contains(err.Error(), "storage.s3.secret-key") {
			t.Errorf("got %v, %v", built, err)
		}
	})
}

func TestNewFromPropertiesTreatsBlankCredentialsAsAbsent(t *testing.T) {
	// Present-but-empty is what an unset environment variable actually looks like.
	for name, overrides := range map[string]map[string]string{
		"a blank access key": {"STORAGE_MODE": "optional", "STORAGE_S3_ACCESS_KEY": ""},
		"a blank secret key": {"STORAGE_MODE": "optional", "STORAGE_S3_SECRET_KEY": ""},
		"whitespace keys":    {"STORAGE_MODE": "optional", "STORAGE_S3_ACCESS_KEY": "  ", "STORAGE_S3_SECRET_KEY": "  "},
	} {
		t.Run(name, func(t *testing.T) {
			built, err := s3.NewFromProperties(properties(t, overrides), slogText(io.Discard))
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := built.(*storage.UnavailableObjectStorage); !ok {
				t.Errorf("got %T", built)
			}
		})
	}
}

func TestNewFromPropertiesRefusesAHalfConfigurationByName(t *testing.T) {
	// A deployment that set credentials has TRIED to configure storage: the useful failure says which
	// piece is missing, rather than falling back as though nobody had asked.
	for name, tc := range map[string]struct {
		overrides map[string]string
		want      string
	}{
		"a blank bucket":               {map[string]string{"STORAGE_S3_BUCKET": ""}, "bucket"},
		"a blank region":               {map[string]string{"STORAGE_S3_REGION": ""}, "region"},
		"a blank endpoint":             {map[string]string{"STORAGE_S3_ENDPOINT": ""}, "endpoint"},
		"an endpoint without a scheme": {map[string]string{"STORAGE_S3_ENDPOINT": "nbg1.your-objectstorage.com"}, "endpoint"},
		"an unparseable endpoint":      {map[string]string{"STORAGE_S3_ENDPOINT": "http://[::1"}, "endpoint"},
		"a negative presign ttl":       {map[string]string{"STORAGE_S3_PRESIGN_TTL": "-5m"}, "presignTtl"},
	} {
		t.Run(name, func(t *testing.T) {
			built, err := s3.NewFromProperties(properties(t, tc.overrides), slogText(io.Discard))
			if !errors.Is(err, storage.ErrInvalidArgument) || !strings.Contains(err.Error(), tc.want) || built != nil {
				t.Errorf("got %v, %v", built, err)
			}
		})
	}
}

func TestNewFromPropertiesWithANilLoggerUsesTheDefault(t *testing.T) {
	var out bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slogText(&out))
	t.Cleanup(func() { slog.SetDefault(previous) })

	built, err := s3.NewFromProperties(properties(t, nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = built.(*s3.Storage).Close()

	if !strings.Contains(out.String(), "Object storage configured") {
		t.Errorf("log %q", out.String())
	}
}
