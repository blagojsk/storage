package storage_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	storage "github.com/blagojsk/storage/golang"
)

func TestUploadRuleValidation(t *testing.T) {
	png := []storage.UploadFormat{storage.FormatPNG}
	for _, tc := range []struct {
		name             string
		allowed          []storage.UploadFormat
		maxBytes         int64
		minLongEdge      int
		maxDecodedPixels int64
		want             string
	}{
		{"empty allowed", nil, 1024, 0, storage.DefaultMaxDecodedPixels, "at least one allowed format"},
		{"zero maxBytes", png, 0, 0, storage.DefaultMaxDecodedPixels, "maxBytes must be positive"},
		{"negative maxBytes", png, -1, 0, storage.DefaultMaxDecodedPixels, "maxBytes must be positive"},
		{"negative minLongEdge", png, 1024, -1, storage.DefaultMaxDecodedPixels, "minLongEdge must not be negative"},
		{"zero maxDecodedPixels", png, 1024, 0, 0, "maxDecodedPixels must be positive"},
		{"negative maxDecodedPixels", png, 1024, 0, -1, "maxDecodedPixels must be positive"},
	} {
		t.Run(tc.name+" is refused", func(t *testing.T) {
			_, err := storage.NewUploadRule(tc.allowed, tc.maxBytes, tc.minLongEdge, tc.maxDecodedPixels)
			if !errors.Is(err, storage.ErrInvalidArgument) || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got %v", err)
			}
		})
	}

	t.Run("a zero minLongEdge is legal", func(t *testing.T) {
		rule, err := storage.NewUploadRule([]storage.UploadFormat{storage.FormatPNG}, 1024, 0, storage.DefaultMaxDecodedPixels)
		if err != nil || rule.MinLongEdge() != 0 {
			t.Errorf("got %v, %v", rule, err)
		}
	})
}

func TestUploadRuleCopiesTheAllowedList(t *testing.T) {
	source := []storage.UploadFormat{storage.FormatPNG}
	rule, err := storage.NewUploadRule(source, 1024, 0, storage.DefaultMaxDecodedPixels)
	if err != nil {
		t.Fatal(err)
	}

	source[0] = storage.FormatJPEG
	_ = append(source, storage.FormatGIF)

	if got := rule.Allowed(); !slices.Equal(got, []storage.UploadFormat{storage.FormatPNG}) {
		t.Errorf("a later change to the caller's slice reached the rule: %v", got)
	}
	rule.Allowed()[0] = storage.FormatPDF
	if !rule.Allows(storage.FormatPNG) || rule.Allows(storage.FormatPDF) {
		t.Error("changing the returned slice reached the rule")
	}
}

func TestUploadRuleOf(t *testing.T) {
	t.Run("builds a rule from varargs", func(t *testing.T) {
		rule, err := storage.UploadRuleOf(5*1024*1024, 32, storage.FormatPNG, storage.FormatJPEG)
		if err != nil {
			t.Fatal(err)
		}
		if rule.MaxBytes() != 5*1024*1024 || rule.MinLongEdge() != 32 {
			t.Errorf("got %v", rule)
		}
		if got := rule.Allowed(); !slices.Equal(got, []storage.UploadFormat{storage.FormatPNG, storage.FormatJPEG}) {
			t.Errorf("got %v", got)
		}
	})

	t.Run("a duplicated format is listed once", func(t *testing.T) {
		rule := storage.MustUploadRuleOf(1024, 0, storage.FormatPNG, storage.FormatPNG)
		if len(rule.Allowed()) != 1 {
			t.Errorf("got %v", rule.Allowed())
		}
	})

	t.Run("the decode bound defaults to 50 megapixels", func(t *testing.T) {
		rule := storage.MustUploadRuleOf(5*1024*1024, 32, storage.FormatPNG)
		if rule.MaxDecodedPixels() != 50_000_000 || rule.MaxDecodedPixels() != storage.DefaultMaxDecodedPixels {
			t.Errorf("got %d", rule.MaxDecodedPixels())
		}
	})

	t.Run("MustUploadRuleOf panics on an invalid rule", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("did not panic")
			}
		}()
		storage.MustUploadRuleOf(0, 0, storage.FormatPNG)
	})
}

func TestUploadRuleAllows(t *testing.T) {
	rule := storage.MustUploadRuleOf(1024, 0, storage.FormatPNG)
	if !rule.Allows(storage.FormatPNG) {
		t.Error("false for an allowed format")
	}
	if rule.Allows(storage.FormatJPEG) {
		t.Error("true for a format not on the list")
	}
}
