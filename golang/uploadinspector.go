package storage

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"slices"
	"strings"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
)

// UploadInspector is the door. It reads what an upload actually is and refuses anything an
// UploadRule does not allow.
//
// Build ONE per rule and share it - it is immutable and safe for concurrent use, and a second
// instance is a second place for the rule to drift.
//
//	rule := storage.MustUploadRuleOf(5*1024*1024, 32, storage.FormatPNG, storage.FormatJPEG)
//	inspector := storage.NewUploadInspector(rule)
//
//	upload, err := inspector.Inspect(data)             // *UploadRejectedError on refusal
//	objects.Put(ctx, key, data, upload.ContentType())  // never the declared content type
//
// There is no method taking a declared content type or a filename, and there will not be. Both are
// written by whoever is uploading. A HEIC announced as image/png passes a declared check, is stored,
// is served back as a PNG, and is rendered by nothing.
//
// Dimensions come from the header via the format's DecodeConfig, never from a full decode - a
// decoder only has to parse the header to answer, so a header that lies about its size is caught by
// UploadRule.MaxDecodedPixels BEFORE anything allocates a buffer for the pixels it describes. Only
// once that bound has cleared does Inspect decode at all, and only to prove the bytes actually
// decode - see ReasonUndecodable. A format with no decoder here (PDF, WEBP, HEIC, AVIF) never
// reaches either check: there is nothing to decode it with, and the format check is the last word
// on it.
type UploadInspector struct {
	rule UploadRule
}

// NewUploadInspector builds the door for rule.
func NewUploadInspector(rule UploadRule) *UploadInspector {
	return &UploadInspector{rule: rule}
}

// Rule is the rule the inspector was built with.
func (u *UploadInspector) Rule() UploadRule { return u.rule }

// Inspect reads the bytes and either describes them or refuses them with an *UploadRejectedError.
//
// The order of the checks is the order of their cost, and it is load-bearing in two places: size
// comes before anything that parses, so an oversized upload is refused without a decoder ever
// touching it; and the megapixel bound comes before the decode, so a header that lies about its
// size is refused before anything allocates a buffer for the pixels it claims. The full order is
// size, then format, then dimensions and minimum edge, then the megapixel bound, then decode.
//
// The last two run only when InspectedUpload.HasDimensions - a format with no decoder here cannot be
// measured OR decoded, and that is unchanged behaviour, not a gap. A format this library DOES read
// (PNG, JPEG, GIF, BMP, TIFF) is always measured, and one whose header cannot be read is refused
// ReasonUndecodable at the dimension step.
func (u *UploadInspector) Inspect(data []byte) (InspectedUpload, error) {
	if len(data) == 0 {
		return InspectedUpload{}, NewUploadRejectedError(ReasonUnreadable, FormatUnknown, "The file is empty.")
	}
	if int64(len(data)) > u.rule.MaxBytes() {
		return InspectedUpload{}, NewUploadRejectedError(ReasonTooLarge, FormatUnknown,
			fmt.Sprintf("The file is %d bytes; at most %d are allowed.", len(data), u.rule.MaxBytes()))
	}
	format := SniffUploadFormat(data)
	if !u.rule.Allows(format) {
		return InspectedUpload{}, u.refuseFormat(format)
	}
	width, height, err := readDimensions(data, format)
	if err != nil {
		return InspectedUpload{}, err
	}
	upload := InspectedUpload{Format: format, Size: len(data), Width: width, Height: height}
	if upload.HasDimensions() {
		if upload.LongEdge() < u.rule.MinLongEdge() {
			return InspectedUpload{}, NewUploadRejectedError(ReasonTooSmall, format,
				fmt.Sprintf("The image is %d×%d; its longest side must be at least %d pixels.",
					upload.Width, upload.Height, u.rule.MinLongEdge()))
		}
		declaredPixels := int64(upload.Width) * int64(upload.Height)
		if declaredPixels > u.rule.MaxDecodedPixels() {
			return InspectedUpload{}, NewUploadRejectedError(ReasonTooLarge, format,
				fmt.Sprintf("The image declares %d×%d — %d pixels; at most %d are allowed before it is decoded.",
					upload.Width, upload.Height, declaredPixels, u.rule.MaxDecodedPixels()))
		}
		if err := ensureDecodable(data, format); err != nil {
			return InspectedUpload{}, err
		}
	}
	return upload, nil
}

// refuseFormat gives HEIC its own reason and its own sentence. Everything else shares one, because
// the useful half of that message is the list of what IS allowed rather than the name of what was
// not.
func (u *UploadInspector) refuseFormat(format UploadFormat) error {
	if format == FormatHEIC {
		return NewUploadRejectedError(ReasonHEICUnsupported, format,
			"HEIC photos are not supported — an iPhone produces them by default. Export the photo as a JPEG and upload that.")
	}
	found := format.String()
	if format == FormatUnknown {
		found = "not a recognised format"
	}
	names := make([]string, 0, len(u.rule.allowed))
	for _, allowed := range u.rule.allowed {
		names = append(names, allowed.String())
	}
	slices.Sort(names)
	return NewUploadRejectedError(ReasonUnsupportedFormat, format,
		fmt.Sprintf("The file is %s; allowed: %s.", found, strings.Join(names, ", ")))
}

// decoders are the formats this package can both measure and decode, which by construction is every
// caller of ensureDecodable. They are keyed by the SNIFFED format rather than left to image.Decode's
// own sniffing, because the sniffer here needs four bytes where the PNG decoder wants eight.
var decoders = map[UploadFormat]struct {
	config func(*bytes.Reader) (image.Config, error)
	decode func(*bytes.Reader) (image.Image, error)
}{
	FormatPNG:  {func(r *bytes.Reader) (image.Config, error) { return png.DecodeConfig(r) }, func(r *bytes.Reader) (image.Image, error) { return png.Decode(r) }},
	FormatJPEG: {func(r *bytes.Reader) (image.Config, error) { return jpeg.DecodeConfig(r) }, func(r *bytes.Reader) (image.Image, error) { return jpeg.Decode(r) }},
	FormatGIF:  {func(r *bytes.Reader) (image.Config, error) { return gif.DecodeConfig(r) }, func(r *bytes.Reader) (image.Image, error) { return gif.Decode(r) }},
	FormatBMP:  {func(r *bytes.Reader) (image.Config, error) { return bmp.DecodeConfig(r) }, func(r *bytes.Reader) (image.Image, error) { return bmp.Decode(r) }},
	FormatTIFF: {func(r *bytes.Reader) (image.Config, error) { return tiff.DecodeConfig(r) }, func(r *bytes.Reader) (image.Image, error) { return tiff.Decode(r) }},
}

// readDimensions reads the HEADER only: 0 and 0 when this package cannot read the sniffed format at
// all, and ReasonUndecodable when it can and these bytes still yield no header.
//
// A format this package has no decoder for PASSES unmeasured - PDF, WEBP, HEIC, AVIF. The format
// check has already established what it is, and there is nothing here to measure it with.
//
// A format this package reads, whose header it cannot read, is a broken file. PNG, JPEG, GIF, BMP
// and TIFF are read by the standard library and golang.org/x/image, so failing on one is not a
// reader's quirk: it is a signature over bytes that are not that format, or a header cut short.
// Passing those unmeasured would also skip the decode, and store a file nothing can render.
func readDimensions(data []byte, format UploadFormat) (width, height int, err error) {
	decoder, ok := decoders[format]
	if !ok {
		return 0, 0, nil
	}
	if format == FormatPNG {
		return readPNGDimensions(data)
	}
	defer func() {
		// A malformed header reaches here as an error from the decoder, or - rarely, from a
		// hand-written format reader - as a panic. Both mean "this is not a real image".
		if recover() != nil {
			width, height, err = 0, 0, undecodable(format)
		}
	}()
	config, decodeErr := decoder.config(bytes.NewReader(data))
	if decodeErr != nil || config.Width <= 0 || config.Height <= 0 {
		return 0, 0, undecodable(format)
	}
	return config.Width, config.Height, nil
}

// ensureDecodable proves the pixels described by the header actually decode, for whatever this
// package can both measure AND decode. It reads from a FRESH reader over the same bytes: the one
// used to measure the dimensions has already been consumed.
func ensureDecodable(data []byte, format UploadFormat) (err error) {
	defer func() {
		// A corrupt or truncated raster reaches here either as an error from the decoder, or - for
		// genuinely malformed pixel data - as a panic (an out-of-range index, say). Both mean "this is
		// not a real image", never "let it through": the whole point of decoding is to catch what the
		// header alone cannot.
		if recover() != nil {
			err = undecodable(format)
		}
	}()
	decoded, decodeErr := decoders[format].decode(bytes.NewReader(data))
	if decodeErr != nil || decoded == nil {
		return undecodable(format)
	}
	return nil
}

func undecodable(format UploadFormat) error {
	return NewUploadRejectedError(ReasonUndecodable, format, fmt.Sprintf("The file is not a decodable %s.", format))
}

// readPNGDimensions reads width and height straight from the IHDR chunk, which must directly follow
// the eight signature bytes, WITHOUT verifying the chunk's checksum. That is what the Java side's
// ImageReader.getWidth/getHeight does, and it is deliberate: the dimensions are read to be bounded,
// not trusted, so a header that lies - or carries a forged checksum - is refused by the
// declared-pixels check before any decoder allocates for it. The decode that follows is what proves
// the file is real. image/png.DecodeConfig verifies the checksum first, which would turn a bomb with
// a bad checksum into a different refusal than the Java library gives.
func readPNGDimensions(data []byte) (width, height int, err error) {
	const headerEnd = 8 + 4 + 4 + 8 // signature, chunk length, "IHDR", width and height
	if len(data) < headerEnd || !bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}) ||
		binary.BigEndian.Uint32(data[8:12]) != 13 || string(data[12:16]) != "IHDR" {
		return 0, 0, undecodable(FormatPNG)
	}
	w, h := binary.BigEndian.Uint32(data[16:20]), binary.BigEndian.Uint32(data[20:24])
	if w == 0 || h == 0 || w > math.MaxInt32 || h > math.MaxInt32 {
		return 0, 0, undecodable(FormatPNG)
	}
	return int(w), int(h), nil
}
