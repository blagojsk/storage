package storage

import "strings"

// UploadFormat is a format this library can RECOGNISE from an upload's leading bytes.
//
// Recognising a format and accepting it are different things, and keeping them apart is the point
// of this type. What an upload may BE is UploadRule's decision; what an upload IS has one answer,
// and knowing it is what lets a refusal say "that is a HEIC, export it as a JPEG" instead of
// "unsupported file".
//
// The list is deliberately wider than any one consumer allows. A format nobody accepts still earns
// its place here if people upload it by accident - which is the entire case for FormatHEIC, and
// most of the case for FormatWEBP and FormatPDF.
type UploadFormat int

const (
	// FormatPNG: 89 50 4E 47.
	FormatPNG UploadFormat = iota

	// FormatJPEG: FF D8 FF. Only the SOI marker and the first byte of the next one are checked.
	FormatJPEG

	// FormatGIF: GIF8, covering both GIF87a and GIF89a.
	FormatGIF

	// FormatWEBP: RIFF at 0 and WEBP at 8 - the marker is not at the start.
	FormatWEBP

	// FormatBMP: BM. Two bytes, which is why it is checked last among the fixed signatures.
	FormatBMP

	// FormatTIFF: II*\0 little-endian or MM\0* big-endian.
	FormatTIFF

	// FormatPDF: %PDF. Not an image, and recognised precisely so a refusal can say which it is.
	FormatPDF

	// FormatHEIC is ISO base media with a HEIF brand - what an iPhone produces by DEFAULT.
	//
	// Named rather than lumped in with the unrecognised, because it is the one wrong format that
	// arrives by accident rather than by intent: no browser displays it, so storing one is a silent
	// failure that surfaces much later as a listing whose photos are blank for everybody. See
	// ReasonHEICUnsupported.
	FormatHEIC

	// FormatAVIF is ISO base media with an AVIF brand. Its own value because browser support
	// differs from HEIC's.
	FormatAVIF

	// FormatUnknown: nothing recognised it.
	//
	// Its content type is application/octet-stream so that a consumer which allows this value -
	// storing arbitrary attachments, say - still hands the store something honest rather than a
	// guess.
	FormatUnknown
)

var formatNames = [...]string{"PNG", "JPEG", "GIF", "WEBP", "BMP", "TIFF", "PDF", "HEIC", "AVIF", "UNKNOWN"}

var formatContentTypes = [...]string{
	"image/png", "image/jpeg", "image/gif", "image/webp", "image/bmp", "image/tiff",
	"application/pdf", "image/heic", "image/avif", "application/octet-stream",
}

// AllUploadFormats lists every format, in declaration order.
func AllUploadFormats() []UploadFormat {
	formats := make([]UploadFormat, len(formatNames))
	for i := range formats {
		formats[i] = UploadFormat(i)
	}
	return formats
}

// String is the format's name (PNG, JPEG, ..., UNKNOWN), which is what a refusal's message shows.
func (f UploadFormat) String() string {
	if f < 0 || int(f) >= len(formatNames) {
		return "UnknownFormat"
	}
	return formatNames[f]
}

// ContentType is the media type to STORE the object under, and to serve it back with.
func (f UploadFormat) ContentType() string {
	if f < 0 || int(f) >= len(formatContentTypes) {
		return formatContentTypes[FormatUnknown]
	}
	return formatContentTypes[f]
}

// The brands that mean HEIF. mif1 and msf1 are the generic image and image sequence brands rather
// than HEVC-specific ones, and a photo carrying one still opens nowhere a JPEG opens, so they
// belong with the rest.
var heicBrands = map[string]bool{
	"heic": true, "heix": true, "heim": true, "heis": true,
	"hevc": true, "hevx": true, "mif1": true, "msf1": true,
}

var avifBrands = map[string]bool{"avif": true, "avis": true}

// SniffUploadFormat reads what these bytes actually are from their leading MAGIC BYTES.
//
// Never from a declared content type or a filename extension. Both are written by whoever is
// uploading; a HEIC announced as image/png would otherwise sail straight through, be stored, be
// served back as a PNG, and be rendered by nothing.
//
// Each signature checks only the bytes IT needs. A single length floor of twelve - WebP's, because
// its marker sits at offset 8 - would make a valid eight-byte PNG stub come back FormatUnknown.
func SniffUploadFormat(data []byte) UploadFormat {
	switch {
	case startsWith(data, 0x89, 'P', 'N', 'G'):
		return FormatPNG
	case startsWith(data, 0xFF, 0xD8, 0xFF):
		return FormatJPEG
	case startsWith(data, 'G', 'I', 'F', '8'):
		return FormatGIF
	case startsWith(data, '%', 'P', 'D', 'F'):
		return FormatPDF
	case startsWith(data, 'I', 'I', 0x2A, 0x00), startsWith(data, 'M', 'M', 0x00, 0x2A):
		return FormatTIFF
	case len(data) >= 12 && startsWith(data, 'R', 'I', 'F', 'F') &&
		data[8] == 'W' && data[9] == 'E' && data[10] == 'B' && data[11] == 'P':
		return FormatWEBP
	}
	if format := sniffISOBaseMedia(data); format != FormatUnknown {
		return format
	}
	// Last, and only two bytes long: 'B','M' is common enough as the start of some other file that
	// anything with a longer, more specific signature must have had its chance first.
	if startsWith(data, 'B', 'M') {
		return FormatBMP
	}
	return FormatUnknown
}

// sniffISOBaseMedia reads "....ftyp" then a four-character brand - the container HEIC and AVIF
// share. The first four bytes are the box size and carry no signature of their own, which is why the
// marker is at offset 4 rather than 0.
func sniffISOBaseMedia(data []byte) UploadFormat {
	if len(data) < 12 || data[4] != 'f' || data[5] != 't' || data[6] != 'y' || data[7] != 'p' {
		return FormatUnknown
	}
	brand := strings.ToLower(string(data[8:12]))
	if heicBrands[brand] {
		return FormatHEIC
	}
	if avifBrands[brand] {
		return FormatAVIF
	}
	return FormatUnknown
}

func startsWith(data []byte, signature ...byte) bool {
	if len(data) < len(signature) {
		return false
	}
	for i, b := range signature {
		if data[i] != b {
			return false
		}
	}
	return true
}
