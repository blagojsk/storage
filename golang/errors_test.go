package storage_test

import (
	"errors"
	"fmt"
	"testing"

	storage "github.com/blagojsk/storage/golang"
)

var errorsKey = storage.MustObjectKey("listings/5/photo")

func TestErrorHierarchy(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		is   []error
	}{
		{"a storage error", storage.NewStorageError("x", nil), []error{storage.ErrStorage}},
		{"an object-not-found error", storage.NewObjectNotFoundError(errorsKey, nil), []error{storage.ErrStorage, storage.ErrObjectNotFound}},
		{"a storage-access error", storage.NewStorageAccessError("denied", 403, "AccessDenied", nil), []error{storage.ErrStorage, storage.ErrStorageAccess}},
		{"a storage-unavailable error", storage.NewStorageUnavailableError("unavailable", nil), []error{storage.ErrStorage, storage.ErrStorageUnavailable}},
		{"an upload-rejected error", storage.NewUploadRejectedError(storage.ReasonTooLarge, storage.FormatPNG, "too big"), []error{storage.ErrStorage, storage.ErrUploadRejected}},
	} {
		t.Run(tc.name+" is a storage error", func(t *testing.T) {
			for _, sentinel := range tc.is {
				if !errors.Is(tc.err, sentinel) {
					t.Errorf("%v does not match %v", tc.err, sentinel)
				}
			}
		})
	}

	t.Run("the kinds do not match each other", func(t *testing.T) {
		unavailable := storage.NewStorageUnavailableError("unavailable", nil)
		access := storage.NewStorageAccessError("denied", 403, "AccessDenied", nil)
		if errors.Is(unavailable, storage.ErrStorageAccess) || errors.Is(access, storage.ErrStorageUnavailable) {
			t.Error("access and unavailable must stay distinct: one says the store answered, the other that nothing did")
		}
		if errors.Is(unavailable, storage.ErrObjectNotFound) || errors.Is(access, storage.ErrUploadRejected) {
			t.Error("unrelated sentinels matched")
		}
	})

	t.Run("a wrapped error still matches", func(t *testing.T) {
		wrapped := fmt.Errorf("saving the logo: %w", storage.NewObjectNotFoundError(errorsKey, nil))
		if !errors.Is(wrapped, storage.ErrObjectNotFound) {
			t.Error("a caller's own wrapping hides the kind")
		}
	})

	t.Run("an invalid key and an invalid argument are not storage errors", func(t *testing.T) {
		_, keyErr := storage.NewObjectKey("")
		_, ruleErr := storage.NewUploadRule(nil, 1, 0, 1)
		for _, err := range []error{keyErr, ruleErr} {
			if errors.Is(err, storage.ErrStorage) {
				t.Errorf("%v matches ErrStorage", err)
			}
		}
	})
}

func TestStorageAccessErrorFields(t *testing.T) {
	t.Run("carries the status code and error code", func(t *testing.T) {
		err := storage.NewStorageAccessError("denied", 403, "AccessDenied", nil)
		if err.StatusCode != 403 || err.ErrorCode != "AccessDenied" || err.Error() != "denied" {
			t.Errorf("got %+v", err)
		}
	})

	t.Run("an empty error code is carried as empty", func(t *testing.T) {
		if err := storage.NewStorageAccessError("denied", 403, "", nil); err.ErrorCode != "" {
			t.Errorf("got %q", err.ErrorCode)
		}
	})

	t.Run("the cause is preserved", func(t *testing.T) {
		cause := errors.New("wire failure")
		err := storage.NewStorageAccessError("denied", 403, "AccessDenied", cause)
		if !errors.Is(err, cause) || errors.Unwrap(err) != cause {
			t.Error("the cause was lost")
		}
	})

	t.Run("errors.As finds it through a wrap", func(t *testing.T) {
		wrapped := fmt.Errorf("put: %w", storage.NewStorageAccessError("denied", 403, "AccessDenied", nil))
		var access *storage.StorageAccessError
		if !errors.As(wrapped, &access) || access.StatusCode != 403 {
			t.Error("errors.As failed")
		}
	})
}

func TestObjectNotFoundErrorFields(t *testing.T) {
	t.Run("carries the key", func(t *testing.T) {
		err := storage.NewObjectNotFoundError(errorsKey, nil)
		if err.Key != errorsKey {
			t.Errorf("got %v", err.Key)
		}
		if err.Error() != "No object at listings/5/photo" {
			t.Errorf("message = %q", err.Error())
		}
	})

	t.Run("the cause is preserved", func(t *testing.T) {
		cause := errors.New("network")
		if err := storage.NewObjectNotFoundError(errorsKey, cause); !errors.Is(err, cause) {
			t.Error("the cause was lost")
		}
	})
}

func TestStorageUnavailableErrorFields(t *testing.T) {
	t.Run("the cause is preserved when given", func(t *testing.T) {
		cause := errors.New("connect timed out")
		err := storage.NewStorageUnavailableError("unavailable", cause)
		if errors.Unwrap(err) != cause {
			t.Error("the cause was lost")
		}
	})

	t.Run("has no cause when none is given", func(t *testing.T) {
		if errors.Unwrap(storage.NewStorageUnavailableError("unavailable", nil)) != nil {
			t.Error("unexpected cause")
		}
	})
}

func TestUploadRejectedErrorFields(t *testing.T) {
	err := storage.NewUploadRejectedError(storage.ReasonHEICUnsupported, storage.FormatHEIC, "export as JPEG")
	if err.Reason != storage.ReasonHEICUnsupported || err.Format != storage.FormatHEIC || err.Error() != "export as JPEG" {
		t.Errorf("got %+v", err)
	}
}

func TestUploadRejectedReasonNames(t *testing.T) {
	want := map[storage.UploadRejectedReason]string{
		storage.ReasonUnsupportedFormat:  "UNSUPPORTED_FORMAT",
		storage.ReasonHEICUnsupported:    "HEIC_UNSUPPORTED",
		storage.ReasonTooLarge:           "TOO_LARGE",
		storage.ReasonTooSmall:           "TOO_SMALL",
		storage.ReasonUnreadable:         "UNREADABLE",
		storage.ReasonUndecodable:        "UNDECODABLE",
		storage.UploadRejectedReason(99): "UNKNOWN_REASON",
	}
	for reason, name := range want {
		if reason.String() != name {
			t.Errorf("%d: got %q, want %q", reason, reason.String(), name)
		}
	}
}
