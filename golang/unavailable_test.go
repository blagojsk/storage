package storage_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	storage "github.com/blagojsk/storage/golang"
)

var unavailableKey = storage.MustObjectKey("listings/5/photo")

func TestUnavailableEveryOperationRefuses(t *testing.T) {
	// Including Exists and Delete - that is the whole point.
	ctx := context.Background()
	for name, operation := range map[string]func(storage.ObjectStorage) error{
		"Put": func(s storage.ObjectStorage) error { return s.Put(ctx, unavailableKey, []byte{1}, "image/png") },
		"PutStream": func(s storage.ObjectStorage) error {
			return s.PutStream(ctx, unavailableKey, bytes.NewReader([]byte{1}), 1, "image/png")
		},
		"Get":    func(s storage.ObjectStorage) error { _, err := s.Get(ctx, unavailableKey); return err },
		"Exists": func(s storage.ObjectStorage) error { _, err := s.Exists(ctx, unavailableKey); return err },
		"Delete": func(s storage.ObjectStorage) error { return s.Delete(ctx, unavailableKey) },
		"PresignGetFor": func(s storage.ObjectStorage) error {
			_, err := s.PresignGetFor(ctx, unavailableKey, 5*time.Minute)
			return err
		},
		"PresignGet": func(s storage.ObjectStorage) error { _, err := s.PresignGet(ctx, unavailableKey); return err },
	} {
		t.Run(name, func(t *testing.T) {
			err := operation(storage.NewUnavailableObjectStorage())
			var unavailable *storage.StorageUnavailableError
			if !errors.Is(err, storage.ErrStorageUnavailable) || !errors.As(err, &unavailable) {
				t.Errorf("got %v", err)
			}
		})
	}
}

func TestUnavailableDefaultMessageNamesBothProperties(t *testing.T) {
	_, err := storage.NewUnavailableObjectStorage().Exists(context.Background(), unavailableKey)
	if err == nil || !strings.Contains(err.Error(), "storage.s3.access-key") || !strings.Contains(err.Error(), "storage.s3.secret-key") {
		t.Errorf("got %v", err)
	}
}

func TestUnavailableCustomMessageIsUsedVerbatim(t *testing.T) {
	_, err := storage.NewUnavailableObjectStorageWithMessage("no bucket for you").Exists(context.Background(), unavailableKey)
	if err == nil || err.Error() != "no bucket for you" {
		t.Errorf("got %v", err)
	}
}
