package storage

import "slices"

// DefaultMaxDecodedPixels is 50 megapixels - comfortably above any real photo, and nowhere near
// what a bomb declares.
const DefaultMaxDecodedPixels int64 = 50_000_000

// UploadRule is what an upload is allowed to be: which formats, how large, and how small.
//
// ONE rule at every door. The value of this type is that a consumer builds it once and hands the
// same value to every upload endpoint - and to the test that asserts its own file picker agrees
// with it. Two copies of the check is two places for one to drift, and the drift is invisible until
// somebody uploads through the door that was not updated.
//
// No defaults, and no presets. Five megabytes and thirty-two pixels are one product's policy, and a
// library constant would make it three products' policy by accident.
//
// An UploadRule is immutable; build it with NewUploadRule or UploadRuleOf.
type UploadRule struct {
	allowed          []UploadFormat // sorted, no duplicates
	maxBytes         int64
	minLongEdge      int
	maxDecodedPixels int64
}

// NewUploadRule validates and builds a rule.
//
//   - allowed are the formats an upload may be; must not be empty. Include FormatUnknown only if
//     arbitrary bytes really are acceptable - it means "whatever nothing recognised".
//   - maxBytes is the largest upload accepted, in bytes; must be positive. Keep a consumer's own
//     transport limit (an HTTP server's body limit, say) ABOVE this, or the server refuses the
//     request first and the caller gets a generic failure instead of a sentence saying what to do.
//   - minLongEdge is the smallest acceptable long edge in pixels, or 0 for no minimum. A junk floor
//     rather than a quality bar - it exists to refuse the 8x8 that renders as a grey square.
//   - maxDecodedPixels is the largest width x height the header may DECLARE before UploadInspector
//     will decode it; must be positive. A header is free to lie about its dimensions, and a decoder
//     allocates a buffer for the pixels it is told about before it has verified a single one of
//     them - a hundred-byte PNG can declare 100000x100000 and turn one upload into a multi-gigabyte
//     allocation. Checked BEFORE decoding, against the header read for InspectedUpload.Width and
//     Height, so it costs nothing beyond the dimension read every upload already pays for.
//
// The allowed slice is copied, so a caller's later change to it cannot reach the rule after the
// doors have been built from it - which is the whole point of building it once.
func NewUploadRule(allowed []UploadFormat, maxBytes int64, minLongEdge int, maxDecodedPixels int64) (UploadRule, error) {
	if len(allowed) == 0 {
		return UploadRule{}, invalidArgument("at least one allowed format is required")
	}
	if maxBytes <= 0 {
		return UploadRule{}, invalidArgument("maxBytes must be positive, was: %d", maxBytes)
	}
	if minLongEdge < 0 {
		return UploadRule{}, invalidArgument("minLongEdge must not be negative, was: %d", minLongEdge)
	}
	if maxDecodedPixels <= 0 {
		return UploadRule{}, invalidArgument("maxDecodedPixels must be positive, was: %d", maxDecodedPixels)
	}
	copied := slices.Clone(allowed)
	slices.Sort(copied)
	return UploadRule{
		allowed:          slices.Compact(copied),
		maxBytes:         maxBytes,
		minLongEdge:      minLongEdge,
		maxDecodedPixels: maxDecodedPixels,
	}, nil
}

// UploadRuleOf is the readable form at a call site: UploadRuleOf(5*1024*1024, 32, FormatPNG,
// FormatJPEG). The decode bound is DefaultMaxDecodedPixels - use NewUploadRule to set a different
// one.
func UploadRuleOf(maxBytes int64, minLongEdge int, allowed ...UploadFormat) (UploadRule, error) {
	return NewUploadRule(allowed, maxBytes, minLongEdge, DefaultMaxDecodedPixels)
}

// MustUploadRuleOf is UploadRuleOf for a rule written as a literal; it panics on an invalid one.
func MustUploadRuleOf(maxBytes int64, minLongEdge int, allowed ...UploadFormat) UploadRule {
	rule, err := UploadRuleOf(maxBytes, minLongEdge, allowed...)
	if err != nil {
		panic(err)
	}
	return rule
}

// Allowed is the formats an upload may be, in declaration order. The slice is a copy.
func (r UploadRule) Allowed() []UploadFormat { return slices.Clone(r.allowed) }

// MaxBytes is the largest upload accepted, in bytes.
func (r UploadRule) MaxBytes() int64 { return r.maxBytes }

// MinLongEdge is the smallest acceptable long edge in pixels, or 0 for no minimum.
func (r UploadRule) MinLongEdge() int { return r.minLongEdge }

// MaxDecodedPixels is the largest width x height the header may declare.
func (r UploadRule) MaxDecodedPixels() int64 { return r.maxDecodedPixels }

// Allows reports whether format is on the rule's list.
func (r UploadRule) Allows(format UploadFormat) bool { return slices.Contains(r.allowed, format) }
