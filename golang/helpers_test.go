package storage_test

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
)

// testdataPath is where fixtures live: the repository's root testdata/, which the Java suite reads too.
func testdataPath(name string) string {
	return filepath.Join("..", "testdata", name)
}

func readFixture(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(testdataPath(name))
	if err != nil {
		t.Fatalf("test fixture %s is missing: %v", name, err)
	}
	return data
}

func encode(t testing.TB, encoder func(*bytes.Buffer, image.Image) error, width, height int) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := encoder(&out, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// pngBytes is a REAL PNG, written by the standard library's encoder.
func pngBytes(t testing.TB, width, height int) []byte {
	return encode(t, func(b *bytes.Buffer, i image.Image) error { return png.Encode(b, i) }, width, height)
}

// jpegBytes is a REAL JPEG, written by the standard library's encoder.
func jpegBytes(t testing.TB, width, height int) []byte {
	return encode(t, func(b *bytes.Buffer, i image.Image) error { return jpeg.Encode(b, i, nil) }, width, height)
}

func gifBytes(t testing.TB, width, height int) []byte {
	return encode(t, func(b *bytes.Buffer, i image.Image) error { return gif.Encode(b, i, nil) }, width, height)
}

func bmpBytes(t testing.TB, width, height int) []byte {
	return encode(t, func(b *bytes.Buffer, i image.Image) error { return bmp.Encode(b, i) }, width, height)
}

func tiffBytes(t testing.TB, width, height int) []byte {
	return encode(t, func(b *bytes.Buffer, i image.Image) error { return tiff.Encode(b, i, nil) }, width, height)
}

// pngHeaderDeclaring is a PNG signature plus a bare IHDR chunk declaring width x height, and
// nothing else - no IDAT, no IEND. The CRC is zeroed rather than computed, as in the Java test: the
// dimensions are read without verifying it, which is exactly the gap MaxDecodedPixels exists to close -
// a header this cheap to forge must not be trusted to size a buffer.
func pngHeaderDeclaring(width, height uint32) []byte {
	signature := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}
	data := binary.BigEndian.AppendUint32(nil, width)
	data = binary.BigEndian.AppendUint32(data, height)
	data = append(data, 8, 2, 0, 0, 0) // bit depth, RGB, compression/filter/interlace
	chunk := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	chunk = append(chunk, "IHDR"...)
	chunk = append(chunk, data...)
	return concat(signature, chunk, []byte{0, 0, 0, 0})
}

// corruptScanJpeg is a real JPEG whose header (SOF0, carrying the dimensions, and the SOS marker
// that follows it) is left completely intact, truncated immediately after that header with a stray
// FF D8 - a second SOI marker - standing in for its entropy-coded scan data. A stray marker where
// compressed pixel data belongs is what a genuinely corrupted transfer looks like once it reaches
// the decoder.
func corruptScanJpeg(t testing.TB, width, height int) []byte {
	t.Helper()
	full := jpegBytes(t, width, height)
	sos := bytes.Index(full, []byte{0xFF, 0xDA})
	if sos < 0 {
		t.Fatal("no SOS marker found in a freshly written JPEG")
	}
	segmentLength := int(binary.BigEndian.Uint16(full[sos+2:]))
	entropyStart := sos + 2 + segmentLength
	truncated := append([]byte{}, full[:entropyStart]...)
	return append(truncated, 0xFF, 0xD8)
}

// isoBaseMedia is the "....ftyp<brand>" container HEIC and AVIF share; the leading four bytes are a
// box size the sniffer ignores.
func isoBaseMedia(brand string) []byte {
	return concat([]byte{0, 0, 0, 24}, []byte("ftyp"), []byte(brand))
}

func concat(parts ...[]byte) []byte {
	return bytes.Join(parts, nil)
}
