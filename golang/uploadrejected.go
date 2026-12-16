package storage

// UploadRejectedReason says why an upload was refused. Distinct values because the sentence a user
// needs differs for each, not because the library does anything different with them.
type UploadRejectedReason int

const (
	// ReasonUnsupportedFormat: the format is not on the rule's list. UploadRejectedError.Format says
	// what it actually was.
	ReasonUnsupportedFormat UploadRejectedReason = iota

	// ReasonHEICUnsupported has its own value, separate from ReasonUnsupportedFormat, because HEIC
	// is what an iPhone produces by DEFAULT.
	//
	// It WILL be tried, by people who have no idea their camera does anything unusual, and the only
	// useful message names the format and says to export as a JPEG. "Unsupported file type" sends
	// that person back to try the same photo again.
	ReasonHEICUnsupported

	// ReasonTooLarge: more bytes than the rule allows, OR - raised before any decoding, from the
	// header alone - a declared width x height over UploadRule.MaxDecodedPixels. Both are "this is
	// too big to accept" from the caller's point of view; the message says which, naming either
	// bytes or pixels.
	ReasonTooLarge

	// ReasonTooSmall: smaller than the rule's minimum long edge. Raised only on a dimension actually
	// READ - dimensions that could not be determined pass, see UploadInspector.
	ReasonTooSmall

	// ReasonUnreadable: no bytes at all. Not "a format nothing recognised" - that is
	// ReasonUnsupportedFormat.
	ReasonUnreadable

	// ReasonUndecodable: the bytes carry the signature of a format this library reads, but are not a
	// real image of it: either the header itself cannot be read, or it parsed and passed every
	// check above while the pixels do not decode. Distinct from ReasonUnreadable, which means no
	// bytes at all: this is the case a corrupt upload, a truncated transfer or a signature over
	// garbage produces. See UploadInspector for which formats this is even checked for.
	ReasonUndecodable
)

var reasonNames = [...]string{
	"UNSUPPORTED_FORMAT", "HEIC_UNSUPPORTED", "TOO_LARGE", "TOO_SMALL", "UNREADABLE", "UNDECODABLE",
}

// String is the reason's name (UNSUPPORTED_FORMAT, HEIC_UNSUPPORTED, ...), the same as the Java enum.
func (r UploadRejectedReason) String() string {
	if r < 0 || int(r) >= len(reasonNames) {
		return "UNKNOWN_REASON"
	}
	return reasonNames[r]
}

// UploadRejectedError says an upload was refused before it reached the store.
//
// The one error here a consumer should MAP rather than log: it is the only failure in this library
// an end user caused and can fix, so it becomes a 400 with a sentence the uploader can act on.
// Which sentence is the consumer's - this library ships no product wording - and Reason plus Format
// are what it writes that sentence from.
type UploadRejectedError struct {
	Reason UploadRejectedReason
	// Format is what the bytes turned out to be, which is FormatUnknown when nothing matched.
	Format  UploadFormat
	Message string
}

// NewUploadRejectedError builds the error.
func NewUploadRejectedError(reason UploadRejectedReason, format UploadFormat, message string) *UploadRejectedError {
	return &UploadRejectedError{Reason: reason, Format: format, Message: message}
}

func (e *UploadRejectedError) Error() string { return e.Message }

// Is makes errors.Is match ErrUploadRejected and ErrStorage.
func (e *UploadRejectedError) Is(target error) bool {
	return target == ErrUploadRejected || target == ErrStorage
}
