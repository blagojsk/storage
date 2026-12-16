package storage_test

import (
	"testing"

	storage "github.com/blagojsk/storage/golang"
)

func TestInspectedUploadContentTypeDelegatesToTheFormat(t *testing.T) {
	upload := storage.InspectedUpload{Format: storage.FormatPNG, Size: 100, Width: 10, Height: 10}
	if upload.ContentType() != "image/png" {
		t.Errorf("got %q", upload.ContentType())
	}
}

func TestInspectedUploadHasDimensions(t *testing.T) {
	for name, tc := range map[string]struct {
		width, height int
		want          bool
	}{
		"true when both width and height are positive": {10, 20, true},
		"false when width is zero":                     {0, 20, false},
		"false when height is zero":                    {10, 0, false},
		"false when both are zero":                     {0, 0, false},
	} {
		t.Run(name, func(t *testing.T) {
			upload := storage.InspectedUpload{Format: storage.FormatPNG, Size: 100, Width: tc.width, Height: tc.height}
			if upload.HasDimensions() != tc.want {
				t.Errorf("got %v", upload.HasDimensions())
			}
		})
	}
}

func TestInspectedUploadLongEdge(t *testing.T) {
	if got := (storage.InspectedUpload{Width: 40, Height: 10}).LongEdge(); got != 40 {
		t.Errorf("the width when width is larger: got %d", got)
	}
	if got := (storage.InspectedUpload{Width: 10, Height: 40}).LongEdge(); got != 40 {
		t.Errorf("the height when height is larger: got %d", got)
	}
}
