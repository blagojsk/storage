package s3_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	storage "github.com/blagojsk/storage/golang"
	"github.com/blagojsk/storage/golang/s3"
)

type modeCase struct {
	Name      string `json:"name"`
	WithS3    bool   `json:"withS3"`
	Mode      string `json:"mode"`
	AccessKey string `json:"accessKey"`
	SecretKey string `json:"secretKey"`
	Expect    string `json:"expect"`
	Message   string `json:"message"`
	MessageGo string `json:"messageGo"`
	S3        struct {
		Endpoint          string `json:"endpoint"`
		Region            string `json:"region"`
		Bucket            string `json:"bucket"`
		PresignTTLSeconds *int64 `json:"presignTtlSeconds"`
	} `json:"s3"`
}

func (c modeCase) properties(t *testing.T) storage.Properties {
	t.Helper()
	props := storage.DefaultProperties()
	if c.Mode != "" {
		mode, err := storage.ParseMode(c.Mode)
		if err != nil {
			t.Fatal(err)
		}
		props.Mode = mode
	}
	props.S3.AccessKey, props.S3.SecretKey = c.AccessKey, c.SecretKey
	props.S3.Endpoint, props.S3.Region, props.S3.Bucket = c.S3.Endpoint, c.S3.Region, c.S3.Bucket
	if c.S3.PresignTTLSeconds != nil {
		props.S3.PresignTTL = time.Duration(*c.S3.PresignTTLSeconds) * time.Second
	}
	return props
}

func TestModeMatrixSharedWithJava(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "modes.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []modeCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if !c.WithS3 {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			built, err := s3.NewFromProperties(c.properties(t), slogText(io.Discard))
			var message string
			switch c.Expect {
			case "s3":
				store, ok := built.(*s3.Storage)
				if err != nil || !ok {
					t.Fatalf("got %T, %v", built, err)
				}
				_ = store.Close()
				return
			case "startup-failure":
				var unavailable *storage.StorageUnavailableError
				if !errors.As(err, &unavailable) || built != nil {
					t.Fatalf("got %v, %v", built, err)
				}
				message = err.Error()
			case "unavailable":
				unavailableStorage, ok := built.(*storage.UnavailableObjectStorage)
				if err != nil || !ok {
					t.Fatalf("got %T, %v", built, err)
				}
				_, err = unavailableStorage.Exists(context.Background(), storage.MustObjectKey("k"))
				message = err.Error()
			case "invalid":
				if !errors.Is(err, storage.ErrInvalidArgument) || built != nil {
					t.Fatalf("got %v, %v", built, err)
				}
				message = strings.TrimPrefix(err.Error(), "invalid argument: ")
			default:
				t.Fatalf("unknown expectation %s", c.Expect)
			}
			if want := c.want(); message != want {
				t.Errorf("message %q, want %q", message, want)
			}
		})
	}
}

func (c modeCase) want() string {
	if c.MessageGo != "" {
		return c.MessageGo
	}
	return c.Message
}
