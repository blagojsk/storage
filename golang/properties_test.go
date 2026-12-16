package storage_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	storage "github.com/blagojsk/storage/golang"
)

func env(values map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		value, ok := values[name]
		return value, ok
	}
}

func mustProperties(t *testing.T, values map[string]string) storage.Properties {
	t.Helper()
	props, err := storage.PropertiesFromEnv(env(values))
	if err != nil {
		t.Fatal(err)
	}
	return props
}

func quietLogger() (*slog.Logger, *bytes.Buffer) {
	var out bytes.Buffer
	return slog.New(slog.NewTextHandler(&out, nil)), &out
}

// The decision matrix: which ObjectStorage a given mode and set of credentials produces, when only
// this package is in play (the s3 package's own matrix is in s3/properties_test.go).
func TestFallbackStorageDecisionMatrix(t *testing.T) {
	namesBothProperties := func(t *testing.T, err error) {
		t.Helper()
		var unavailable *storage.StorageUnavailableError
		if !errors.As(err, &unavailable) ||
			!strings.Contains(err.Error(), "storage.s3.access-key") ||
			!strings.Contains(err.Error(), "storage.s3.secret-key") {
			t.Errorf("got %v", err)
		}
	}
	namesTheS3Package := func(t *testing.T, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "github.com/blagojsk/storage/golang/s3") {
			t.Errorf("got %v", err)
		}
	}

	t.Run("default mode, no credentials: fails startup, naming both properties", func(t *testing.T) {
		logger, _ := quietLogger()
		_, err := storage.FallbackStorage(mustProperties(t, nil), logger)
		namesBothProperties(t, err)
	})

	t.Run("required mode, no credentials: fails startup the same way", func(t *testing.T) {
		logger, _ := quietLogger()
		_, err := storage.FallbackStorage(mustProperties(t, map[string]string{"STORAGE_MODE": "required"}), logger)
		namesBothProperties(t, err)
	})

	t.Run("optional mode, no credentials: starts with UnavailableObjectStorage", func(t *testing.T) {
		logger, logged := quietLogger()
		fallback, err := storage.FallbackStorage(mustProperties(t, map[string]string{"STORAGE_MODE": "optional"}), logger)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := fallback.(*storage.UnavailableObjectStorage); !ok {
			t.Errorf("got %T", fallback)
		}
		if !strings.Contains(logged.String(), "level=WARN") {
			t.Error("the degraded start was not warned about")
		}
	})

	t.Run("required mode, credentials present, no S3 package: fails startup naming it", func(t *testing.T) {
		logger, _ := quietLogger()
		_, err := storage.FallbackStorage(mustProperties(t, map[string]string{
			"STORAGE_MODE": "required", "STORAGE_S3_ACCESS_KEY": "access", "STORAGE_S3_SECRET_KEY": "secret",
		}), logger)
		namesTheS3Package(t, err)
	})

	t.Run("optional mode, credentials present, no S3 package: starts unavailable, message names the package", func(t *testing.T) {
		logger, _ := quietLogger()
		fallback, err := storage.FallbackStorage(mustProperties(t, map[string]string{
			"STORAGE_MODE": "optional", "STORAGE_S3_ACCESS_KEY": "access", "STORAGE_S3_SECRET_KEY": "secret",
		}), logger)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := fallback.(*storage.UnavailableObjectStorage); !ok {
			t.Fatalf("got %T", fallback)
		}
		_, err = fallback.Exists(context.Background(), storage.MustObjectKey("x"))
		namesTheS3Package(t, err)
	})

	t.Run("a nil logger falls back to the default one", func(t *testing.T) {
		var out bytes.Buffer
		previous := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&out, nil)))
		t.Cleanup(func() { slog.SetDefault(previous) })

		if _, err := storage.FallbackStorage(mustProperties(t, map[string]string{"STORAGE_MODE": "optional"}), nil); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "level=WARN") {
			t.Error("the default logger was not used")
		}
	})
}

// Present-but-empty is what an unset environment variable actually looks like.
func TestBlankCredentialsBehaveLikeAbsentOnes(t *testing.T) {
	logger, _ := quietLogger()
	props := mustProperties(t, map[string]string{"STORAGE_S3_ACCESS_KEY": "", "STORAGE_S3_SECRET_KEY": ""})

	_, err := storage.FallbackStorage(props, logger)

	if err == nil || !strings.Contains(err.Error(), "storage.s3.access-key") || !strings.Contains(err.Error(), "storage.s3.secret-key") {
		t.Errorf("got %v", err)
	}
}

func TestPropertiesBinding(t *testing.T) {
	t.Run("Configured is false when both keys are absent", func(t *testing.T) {
		if mustProperties(t, nil).Configured() {
			t.Error("configured")
		}
	})

	t.Run("Configured is false when the keys are whitespace only", func(t *testing.T) {
		props := mustProperties(t, map[string]string{"STORAGE_S3_ACCESS_KEY": "   ", "STORAGE_S3_SECRET_KEY": "   "})
		if props.Configured() {
			t.Error("configured")
		}
	})

	t.Run("Configured is false when only one key is set", func(t *testing.T) {
		if mustProperties(t, map[string]string{"STORAGE_S3_ACCESS_KEY": "access"}).Configured() {
			t.Error("configured with no secret key")
		}
	})

	t.Run("Configured is true when both keys are set", func(t *testing.T) {
		props := mustProperties(t, map[string]string{"STORAGE_S3_ACCESS_KEY": "access", "STORAGE_S3_SECRET_KEY": "secret"})
		if !props.Configured() {
			t.Error("not configured")
		}
	})

	t.Run("the presign ttl defaults to fifteen minutes", func(t *testing.T) {
		if got := mustProperties(t, nil).S3.PresignTTL; got != 15*time.Minute {
			t.Errorf("got %s", got)
		}
	})

	t.Run("path style defaults to false", func(t *testing.T) {
		if mustProperties(t, nil).S3.PathStyle {
			t.Error("path-style by default")
		}
	})

	t.Run("the mode defaults to required", func(t *testing.T) {
		if got := mustProperties(t, nil).Mode; got != storage.ModeRequired {
			t.Errorf("got %v", got)
		}
	})

	t.Run("storage.mode=optional binds case-insensitively", func(t *testing.T) {
		for _, spelling := range []string{"optional", "OPTIONAL", "Optional", " optional "} {
			if got := mustProperties(t, map[string]string{"STORAGE_MODE": spelling}).Mode; got != storage.ModeOptional {
				t.Errorf("%q: got %v", spelling, got)
			}
		}
	})

	t.Run("an unknown mode is refused rather than quietly becoming the default", func(t *testing.T) {
		_, err := storage.PropertiesFromEnv(env(map[string]string{"STORAGE_MODE": "sometimes"}))
		if !errors.Is(err, storage.ErrInvalidArgument) || !strings.Contains(err.Error(), "sometimes") {
			t.Errorf("got %v", err)
		}
	})

	t.Run("an empty mode keeps the default, like any unset variable", func(t *testing.T) {
		if got := mustProperties(t, map[string]string{"STORAGE_MODE": ""}).Mode; got != storage.ModeRequired {
			t.Errorf("got %v", got)
		}
	})

	t.Run("every STORAGE_S3_* variable binds", func(t *testing.T) {
		props := mustProperties(t, map[string]string{
			"STORAGE_S3_ENDPOINT":    "https://nbg1.your-objectstorage.com",
			"STORAGE_S3_REGION":      "nbg1",
			"STORAGE_S3_BUCKET":      "sample-photos",
			"STORAGE_S3_ACCESS_KEY":  "AK",
			"STORAGE_S3_SECRET_KEY":  "SECRET",
			"STORAGE_S3_PRESIGN_TTL": "2h",
			"STORAGE_S3_PATH_STYLE":  "TRUE",
		})
		want := storage.S3Properties{
			Endpoint: "https://nbg1.your-objectstorage.com", Region: "nbg1", Bucket: "sample-photos",
			AccessKey: "AK", SecretKey: "SECRET", PresignTTL: 2 * time.Hour, PathStyle: true,
		}
		if props.S3 != want {
			t.Errorf("got %+v, want %+v", props.S3, want)
		}
	})

	t.Run("a presign ttl is read in Go form and in ISO-8601 form", func(t *testing.T) {
		for spelling, want := range map[string]time.Duration{
			"15m": 15 * time.Minute, "90s": 90 * time.Second, "PT15M": 15 * time.Minute,
			"PT1H30M": 90 * time.Minute, "pt0.5s": 500 * time.Millisecond, "PT2H": 2 * time.Hour,
		} {
			if got := mustProperties(t, map[string]string{"STORAGE_S3_PRESIGN_TTL": spelling}).S3.PresignTTL; got != want {
				t.Errorf("%q: got %s, want %s", spelling, got, want)
			}
		}
	})

	t.Run("a presign ttl that is not a duration is refused", func(t *testing.T) {
		for _, spelling := range []string{"soon", "PT", "PT15", "PT1X", "P1D", "PTM"} {
			_, err := storage.PropertiesFromEnv(env(map[string]string{"STORAGE_S3_PRESIGN_TTL": spelling}))
			if !errors.Is(err, storage.ErrInvalidArgument) {
				t.Errorf("%q: got %v", spelling, err)
			}
		}
	})

	t.Run("a path style that is not a boolean is refused", func(t *testing.T) {
		_, err := storage.PropertiesFromEnv(env(map[string]string{"STORAGE_S3_PATH_STYLE": "maybe"}))
		if !errors.Is(err, storage.ErrInvalidArgument) {
			t.Errorf("got %v", err)
		}
	})
}

func TestModeStrings(t *testing.T) {
	if storage.ModeRequired.String() != "required" || storage.ModeOptional.String() != "optional" {
		t.Error("a mode's string is its property spelling")
	}
	if _, err := storage.ParseMode("required"); err != nil {
		t.Error(err)
	}
}
