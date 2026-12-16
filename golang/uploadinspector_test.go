package storage_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	storage "github.com/blagojsk/storage/golang"
)

var pngJpegRule = storage.MustUploadRuleOf(5*1024*1024, 32, storage.FormatPNG, storage.FormatJPEG)

func inspect(t *testing.T, rule storage.UploadRule, data []byte) (storage.InspectedUpload, *storage.UploadRejectedError) {
	t.Helper()
	upload, err := storage.NewUploadInspector(rule).Inspect(data)
	if err == nil {
		return upload, nil
	}
	var rejected *storage.UploadRejectedError
	if !errors.As(err, &rejected) || !errors.Is(err, storage.ErrUploadRejected) || !errors.Is(err, storage.ErrStorage) {
		t.Fatalf("not an upload refusal: %T %v", err, err)
	}
	return upload, rejected
}

func expectRejected(t *testing.T, rule storage.UploadRule, data []byte, reason storage.UploadRejectedReason) *storage.UploadRejectedError {
	t.Helper()
	_, rejected := inspect(t, rule, data)
	if rejected == nil {
		t.Fatalf("accepted, want %s", reason)
	}
	if rejected.Reason != reason {
		t.Fatalf("reason %s (%s), want %s", rejected.Reason, rejected.Message, reason)
	}
	return rejected
}

func TestInspectUnreadable(t *testing.T) {
	t.Run("nil bytes are unreadable", func(t *testing.T) {
		rejected := expectRejected(t, pngJpegRule, nil, storage.ReasonUnreadable)
		if rejected.Format != storage.FormatUnknown {
			t.Errorf("format %s", rejected.Format)
		}
	})
	t.Run("empty bytes are unreadable", func(t *testing.T) {
		expectRejected(t, pngJpegRule, []byte{}, storage.ReasonUnreadable)
	})
}

func TestInspectTooLarge(t *testing.T) {
	t.Run("bytes over the limit are rejected", func(t *testing.T) {
		rejected := expectRejected(t, storage.MustUploadRuleOf(10, 0, storage.FormatPNG), pngBytes(t, 1, 1), storage.ReasonTooLarge)
		if !strings.Contains(rejected.Message, "bytes") {
			t.Errorf("the message should name bytes: %q", rejected.Message)
		}
	})

	t.Run("size is checked BEFORE the format - an oversized, unsupported-format upload is still TOO_LARGE", func(t *testing.T) {
		expectRejected(t, storage.MustUploadRuleOf(4, 0, storage.FormatPNG), []byte("%PDF-1.7"), storage.ReasonTooLarge)
	})
}

func TestInspectUnsupportedFormat(t *testing.T) {
	t.Run("a GIF against a PNG+JPEG rule is rejected naming the detected format", func(t *testing.T) {
		rejected := expectRejected(t, pngJpegRule, []byte("GIF89a"), storage.ReasonUnsupportedFormat)
		if rejected.Format != storage.FormatGIF {
			t.Errorf("format %s", rejected.Format)
		}
		if rejected.Message != "The file is GIF; allowed: JPEG, PNG." {
			t.Errorf("message %q", rejected.Message)
		}
	})

	t.Run("a WebP against a PNG+JPEG rule is rejected", func(t *testing.T) {
		webp := concat([]byte("RIFF"), []byte{0, 0, 0, 0}, []byte("WEBP"))
		if rejected := expectRejected(t, pngJpegRule, webp, storage.ReasonUnsupportedFormat); rejected.Format != storage.FormatWEBP {
			t.Errorf("format %s", rejected.Format)
		}
	})

	t.Run("a PDF against a PNG+JPEG rule is rejected", func(t *testing.T) {
		if rejected := expectRejected(t, pngJpegRule, []byte("%PDF-1.7"), storage.ReasonUnsupportedFormat); rejected.Format != storage.FormatPDF {
			t.Errorf("format %s", rejected.Format)
		}
	})

	t.Run("an unknown format against a PNG+JPEG rule is rejected", func(t *testing.T) {
		rejected := expectRejected(t, pngJpegRule, []byte{1, 2, 3}, storage.ReasonUnsupportedFormat)
		if rejected.Format != storage.FormatUnknown || !strings.Contains(rejected.Message, "not a recognised format") {
			t.Errorf("got %+v", rejected)
		}
	})
}

func TestInspectHEICUnsupported(t *testing.T) {
	// HEIC gets its own reason and a message naming JPEG as the way out.
	rejected := expectRejected(t, pngJpegRule, isoBaseMedia("heic"), storage.ReasonHEICUnsupported)
	if !strings.Contains(rejected.Message, "JPEG") {
		t.Errorf("message %q", rejected.Message)
	}
	if rejected.Reason == storage.ReasonUnsupportedFormat {
		t.Error("HEIC must not share UNSUPPORTED_FORMAT")
	}
}

func TestInspectTooSmall(t *testing.T) {
	t.Run("a one-by-one PNG under the minimum is rejected", func(t *testing.T) {
		rejected := expectRejected(t, pngJpegRule, pngBytes(t, 1, 1), storage.ReasonTooSmall)
		if rejected.Message != "The image is 1×1; its longest side must be at least 32 pixels." {
			t.Errorf("message %q", rejected.Message)
		}
	})
	t.Run("a one-by-one JPEG under the minimum is rejected", func(t *testing.T) {
		expectRejected(t, pngJpegRule, jpegBytes(t, 1, 1), storage.ReasonTooSmall)
	})
}

func TestInspectTooLargeDeclaredPixels(t *testing.T) {
	t.Run("a header declaring 20000×20000 is refused before it is decoded, naming pixels", func(t *testing.T) {
		rejected := expectRejected(t, storage.MustUploadRuleOf(1024, 0, storage.FormatPNG), pngHeaderDeclaring(20_000, 20_000), storage.ReasonTooLarge)
		if !strings.Contains(rejected.Message, "pixels") {
			t.Errorf("message %q", rejected.Message)
		}
	})

	t.Run(`a header declaring EXACTLY the bound clears the pixel check - "over", not "at or over"`, func(t *testing.T) {
		// The header-only bytes have no IDAT/IEND, so they cannot decode either way; what this proves
		// is which check is REACHED. TOO_LARGE would mean the bound is "at or over"; UNDECODABLE
		// proves 100 pixels against a bound of 100 cleared the pixel check and fell through to the
		// decode this rule's job is to guard.
		rule, err := storage.NewUploadRule([]storage.UploadFormat{storage.FormatPNG}, 1024*1024, 0, 100)
		if err != nil {
			t.Fatal(err)
		}
		expectRejected(t, rule, pngHeaderDeclaring(10, 10), storage.ReasonUndecodable)
	})

	t.Run("one pixel over the bound is TOO_LARGE", func(t *testing.T) {
		rule, _ := storage.NewUploadRule([]storage.UploadFormat{storage.FormatPNG}, 1024*1024, 0, 100)
		expectRejected(t, rule, pngHeaderDeclaring(101, 1), storage.ReasonTooLarge)
	})

	t.Run("a dimension product that overflows 32 bits is still measured in 64", func(t *testing.T) {
		expectRejected(t, storage.MustUploadRuleOf(1024, 0, storage.FormatPNG), pngHeaderDeclaring(1<<30, 1<<30), storage.ReasonTooLarge)
	})
}

func TestAForgedHeaderChecksumDoesNotHideABomb(t *testing.T) {
	// The dimensions are read without verifying the IHDR checksum, as the Java side does, so a bomb
	// with a bad checksum is refused as TOO_LARGE before anything decodes it.
	bomb := pngHeaderDeclaring(20_000, 20_000)
	if !bytes.HasSuffix(bomb, []byte{0, 0, 0, 0}) {
		t.Fatal("the helper should forge a zero checksum")
	}

	expectRejected(t, storage.MustUploadRuleOf(1024, 0, storage.FormatPNG), bomb, storage.ReasonTooLarge)
}

func TestInspectUndecodable(t *testing.T) {
	t.Run("a PNG with a valid signature and header but a corrupt IDAT is UNDECODABLE, not accepted", func(t *testing.T) {
		// The exact 100-byte file a real browser reported as a broken image, from the repository's
		// shared testdata/: a valid signature, a 64x48 IHDR (its checksums were never valid), and an IDAT whose zlib stream
		// fails. The point of the real artifact is that this inspector must refuse precisely what
		// actually reached a user, not a stand-in for it.
		rejected := expectRejected(t, pngJpegRule, readFixture(t, "pixel-undecodable.png"), storage.ReasonUndecodable)
		if rejected.Format != storage.FormatPNG {
			t.Errorf("format %s", rejected.Format)
		}
	})

	t.Run("a JPEG whose header reads fine but whose scan data is corrupt is UNDECODABLE", func(t *testing.T) {
		rejected := expectRejected(t, pngJpegRule, corruptScanJpeg(t, 64, 48), storage.ReasonUndecodable)
		if rejected.Format != storage.FormatJPEG {
			t.Errorf("format %s", rejected.Format)
		}
	})

	t.Run("the fixture's header really does read fine, so it is the decode that refuses it", func(t *testing.T) {
		// With a rule that allows no PNG this would be UNSUPPORTED_FORMAT; with the pixel bound
		// lowered below 64x48 it must become TOO_LARGE, proving the header is measured first.
		rule, _ := storage.NewUploadRule([]storage.UploadFormat{storage.FormatPNG}, 1024*1024, 0, 64*48-1)
		expectRejected(t, rule, readFixture(t, "pixel-undecodable.png"), storage.ReasonTooLarge)
	})
}

func TestInspectHappyPath(t *testing.T) {
	t.Run("the LONG edge is what counts, not the short one - 31x40 clears a minimum of 32", func(t *testing.T) {
		data := pngBytes(t, 31, 40)
		upload, rejected := inspect(t, pngJpegRule, data)
		if rejected != nil {
			t.Fatal(rejected)
		}
		if upload.Format != storage.FormatPNG || upload.ContentType() != "image/png" || upload.Size != len(data) ||
			upload.Width != 31 || upload.Height != 40 || !upload.HasDimensions() || upload.LongEdge() != 40 {
			t.Errorf("got %+v", upload)
		}
	})

	t.Run("a JPEG at the minimum long edge passes", func(t *testing.T) {
		data := jpegBytes(t, 31, 40)
		upload, rejected := inspect(t, pngJpegRule, data)
		if rejected != nil {
			t.Fatal(rejected)
		}
		if upload.Format != storage.FormatJPEG || upload.ContentType() != "image/jpeg" || upload.Size != len(data) ||
			upload.Width != 31 || upload.Height != 40 || !upload.HasDimensions() || upload.LongEdge() != 40 {
			t.Errorf("got %+v", upload)
		}
	})

	t.Run("a GIF, a BMP and a TIFF are measured and decoded too", func(t *testing.T) {
		rule := storage.MustUploadRuleOf(1024*1024, 0, storage.FormatGIF, storage.FormatBMP, storage.FormatTIFF)
		for name, tc := range map[string]struct {
			data   []byte
			format storage.UploadFormat
		}{
			"gif": {gifBytes(t, 12, 7), storage.FormatGIF},
			"bmp": {bmpBytes(t, 12, 7), storage.FormatBMP},
			"tif": {tiffBytes(t, 12, 7), storage.FormatTIFF},
		} {
			upload, rejected := inspect(t, rule, tc.data)
			if rejected != nil {
				t.Fatalf("%s: %v", name, rejected)
			}
			if upload.Format != tc.format || upload.Width != 12 || upload.Height != 7 {
				t.Errorf("%s: got %+v", name, upload)
			}
		}
	})

	t.Run("a HEIC against a rule that allows it passes", func(t *testing.T) {
		upload, rejected := inspect(t, storage.MustUploadRuleOf(1024, 0, storage.FormatHEIC), isoBaseMedia("heic"))
		if rejected != nil || upload.Format != storage.FormatHEIC {
			t.Errorf("got %+v, %v", upload, rejected)
		}
	})

	t.Run("unreadable dimensions PASS the minimum-size check - a library quirk must not become a rejected upload", func(t *testing.T) {
		webp := concat([]byte("RIFF"), []byte{0, 0, 0, 0}, []byte("WEBP"))
		upload, rejected := inspect(t, storage.MustUploadRuleOf(1024, 32, storage.FormatWEBP), webp)
		if rejected != nil {
			t.Fatal(rejected)
		}
		if upload.Format != storage.FormatWEBP || upload.Width != 0 || upload.Height != 0 || upload.HasDimensions() {
			t.Errorf("got %+v", upload)
		}
	})

	t.Run("unreadable dimensions pass the minimum for PDF too", func(t *testing.T) {
		upload, rejected := inspect(t, storage.MustUploadRuleOf(1024, 32, storage.FormatPDF), []byte("%PDF-1.7"))
		if rejected != nil || upload.HasDimensions() {
			t.Errorf("got %+v, %v", upload, rejected)
		}
	})

	t.Run("a truncated PNG (the sniffed signature and nothing else) is UNDECODABLE, not accepted", func(t *testing.T) {
		truncated := []byte{0x89, 'P', 'N', 'G', 0, 0, 0, 0}
		rejected := expectRejected(t, storage.MustUploadRuleOf(1024, 32, storage.FormatPNG), truncated, storage.ReasonUndecodable)
		if rejected.Format != storage.FormatPNG {
			t.Errorf("format %s", rejected.Format)
		}
	})

	t.Run("a full PNG signature over zeros - no header at all - is UNDECODABLE, not stored unmeasured", func(t *testing.T) {
		garbage := make([]byte, 64*1024)
		copy(garbage, []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A})
		expectRejected(t, storage.MustUploadRuleOf(1024*1024, 32, storage.FormatPNG), garbage, storage.ReasonUndecodable)
	})

	t.Run("a JPEG start-of-image marker over garbage is UNDECODABLE", func(t *testing.T) {
		garbage := make([]byte, 4*1024)
		copy(garbage, []byte{0xFF, 0xD8, 0xFF})
		expectRejected(t, storage.MustUploadRuleOf(1024*1024, 32, storage.FormatJPEG), garbage, storage.ReasonUndecodable)
	})

	t.Run("signatures of the other readable formats over garbage are UNDECODABLE too", func(t *testing.T) {
		for name, tc := range map[string]struct {
			signature []byte
			format    storage.UploadFormat
		}{
			"gif":    {[]byte("GIF89a"), storage.FormatGIF},
			"bmp":    {[]byte("BM"), storage.FormatBMP},
			"tiff":   {[]byte{'I', 'I', 0x2A, 0x00}, storage.FormatTIFF},
			"tiffBE": {[]byte{'M', 'M', 0x00, 0x2A}, storage.FormatTIFF},
		} {
			garbage := make([]byte, 2*1024)
			copy(garbage, tc.signature)
			t.Run(name, func(t *testing.T) {
				expectRejected(t, storage.MustUploadRuleOf(1024*1024, 0, tc.format), garbage, storage.ReasonUndecodable)
			})
		}
	})
}

func TestInspectorConstruction(t *testing.T) {
	inspector := storage.NewUploadInspector(pngJpegRule)

	if got := inspector.Rule(); got.MaxBytes() != pngJpegRule.MaxBytes() || got.MinLongEdge() != pngJpegRule.MinLongEdge() ||
		!got.Allows(storage.FormatPNG) || !got.Allows(storage.FormatJPEG) || got.Allows(storage.FormatGIF) {
		t.Errorf("Rule() returned %v", got)
	}
}

func TestInspectorIsSafeForConcurrentUse(t *testing.T) {
	inspector := storage.NewUploadInspector(pngJpegRule)
	data := pngBytes(t, 40, 40)
	done := make(chan error, 8)
	for range 8 {
		go func() {
			_, err := inspector.Inspect(data)
			done <- err
		}()
	}
	for range 8 {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
}
