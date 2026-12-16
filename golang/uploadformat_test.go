package storage_test

import (
	"testing"

	storage "github.com/blagojsk/storage/golang"
)

func expectFormat(t *testing.T, data []byte, want storage.UploadFormat) {
	t.Helper()
	if got := storage.SniffUploadFormat(data); got != want {
		t.Errorf("sniffed %s, want %s", got, want)
	}
}

func TestSniffRealPNGBytes(t *testing.T) {
	expectFormat(t, pngBytes(t, 1, 1), storage.FormatPNG)
	expectFormat(t, pngBytes(t, 31, 40), storage.FormatPNG)
}

func TestSniffRealJPEGBytes(t *testing.T) {
	expectFormat(t, jpegBytes(t, 1, 1), storage.FormatJPEG)
	expectFormat(t, jpegBytes(t, 31, 40), storage.FormatJPEG)
}

func TestSniffRealGIFBMPAndTIFFBytes(t *testing.T) {
	expectFormat(t, gifBytes(t, 4, 4), storage.FormatGIF)
	expectFormat(t, bmpBytes(t, 4, 4), storage.FormatBMP)
	expectFormat(t, tiffBytes(t, 4, 4), storage.FormatTIFF)
}

func TestSniffHandWrittenHeaders(t *testing.T) {
	t.Run("GIF89a sniffs as GIF", func(t *testing.T) {
		expectFormat(t, []byte("GIF89a"), storage.FormatGIF)
	})
	t.Run("GIF87a sniffs as GIF", func(t *testing.T) {
		expectFormat(t, []byte("GIF87a"), storage.FormatGIF)
	})
	t.Run("a WebP RIFF container sniffs as WEBP", func(t *testing.T) {
		expectFormat(t, concat([]byte("RIFF"), []byte{0, 0, 0, 0}, []byte("WEBP")), storage.FormatWEBP)
	})
	t.Run("BM sniffs as BMP", func(t *testing.T) {
		expectFormat(t, concat([]byte("BM"), []byte{0, 0, 0, 0, 0, 0}), storage.FormatBMP)
	})
	t.Run("little-endian TIFF sniffs as TIFF", func(t *testing.T) {
		expectFormat(t, []byte{'I', 'I', 0x2A, 0x00}, storage.FormatTIFF)
	})
	t.Run("big-endian TIFF sniffs as TIFF", func(t *testing.T) {
		expectFormat(t, []byte{'M', 'M', 0x00, 0x2A}, storage.FormatTIFF)
	})
	t.Run("a PDF header sniffs as PDF", func(t *testing.T) {
		expectFormat(t, []byte("%PDF-1.7"), storage.FormatPDF)
	})
}

func TestSniffHEIC(t *testing.T) {
	for _, brand := range []string{"heic", "heix", "heim", "heis", "hevc", "hevx", "mif1", "msf1"} {
		t.Run(brand+" sniffs as HEIC", func(t *testing.T) {
			expectFormat(t, isoBaseMedia(brand), storage.FormatHEIC)
		})
	}
	t.Run("brand matching is case-insensitive", func(t *testing.T) {
		expectFormat(t, isoBaseMedia("HEIC"), storage.FormatHEIC)
	})
}

func TestSniffAVIF(t *testing.T) {
	for _, brand := range []string{"avif", "avis"} {
		t.Run(brand+" sniffs as AVIF", func(t *testing.T) {
			expectFormat(t, isoBaseMedia(brand), storage.FormatAVIF)
		})
	}
}

func TestSniffUnknown(t *testing.T) {
	t.Run("nil bytes are unknown", func(t *testing.T) { expectFormat(t, nil, storage.FormatUnknown) })
	t.Run("empty bytes are unknown", func(t *testing.T) { expectFormat(t, []byte{}, storage.FormatUnknown) })
	t.Run("three random bytes are unknown", func(t *testing.T) { expectFormat(t, []byte{1, 2, 3}, storage.FormatUnknown) })
	t.Run("an ftyp container with an unrecognised brand is unknown, not HEIC or AVIF", func(t *testing.T) {
		expectFormat(t, isoBaseMedia("qt  "), storage.FormatUnknown)
	})
	t.Run("a RIFF container that is not WEBP (a WAV, say) is unknown", func(t *testing.T) {
		expectFormat(t, concat([]byte("RIFF"), []byte{0, 0, 0, 0}, []byte("WAVE")), storage.FormatUnknown)
	})
	t.Run("a RIFF header too short to carry the WEBP marker is unknown", func(t *testing.T) {
		expectFormat(t, []byte("RIFF\x00\x00"), storage.FormatUnknown)
	})
}

func TestSniffSignatureBoundaries(t *testing.T) {
	t.Run("each signature checks only the bytes IT needs - an eight-byte PNG stub still sniffs as PNG", func(t *testing.T) {
		expectFormat(t, []byte{0x89, 'P', 'N', 'G', 0, 0, 0, 0}, storage.FormatPNG)
	})
}

func TestUploadFormatContentTypes(t *testing.T) {
	want := map[storage.UploadFormat]string{
		storage.FormatPNG:     "image/png",
		storage.FormatJPEG:    "image/jpeg",
		storage.FormatGIF:     "image/gif",
		storage.FormatWEBP:    "image/webp",
		storage.FormatBMP:     "image/bmp",
		storage.FormatTIFF:    "image/tiff",
		storage.FormatPDF:     "application/pdf",
		storage.FormatHEIC:    "image/heic",
		storage.FormatAVIF:    "image/avif",
		storage.FormatUnknown: "application/octet-stream",
	}
	all := storage.AllUploadFormats()
	if len(all) != len(want) {
		t.Fatalf("%d formats, %d expectations: a new format needs a content type test", len(all), len(want))
	}
	for _, format := range all {
		if got := format.ContentType(); got != want[format] {
			t.Errorf("%s: content type %q, want %q", format, got, want[format])
		}
	}
}

func TestUploadFormatNames(t *testing.T) {
	if storage.FormatHEIC.String() != "HEIC" || storage.FormatUnknown.String() != "UNKNOWN" {
		t.Error("a format's string is its name")
	}
	if storage.UploadFormat(99).String() != "UnknownFormat" || storage.UploadFormat(-1).String() != "UnknownFormat" {
		t.Error("an out-of-range format must not panic")
	}
	if storage.UploadFormat(99).ContentType() != "application/octet-stream" {
		t.Error("an out-of-range format is stored as honest binary")
	}
}
