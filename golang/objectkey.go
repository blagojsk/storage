package storage

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// MaxKeyLength is S3's own limit, in UTF-8 bytes; the check below is in UTF-16 code units (Java's
// chars, which is what the Java library counts), which is stricter for anything non-ASCII and never
// laxer. A store with a shorter limit says so itself - a library-invented number below this one
// would refuse keys a consumer's store accepts.
const MaxKeyLength = 1024

// ObjectKey is where an object lives in the bucket: a validated, slash-separated path.
//
// A key is built from ids the product already owns, and NEVER from an uploaded filename. A
// filename is user input, and using one is a path traversal and a collision at once - two people
// uploading roof.jpg would overwrite each other, and one uploading ../../other-tenant/logo would
// write outside their own prefix. The validation below refuses the shapes that make traversal
// possible, but that is a BACKSTOP: the rule is what you compose the key FROM.
//
//	storage.MustObjectKey(fmt.Sprintf("organizations/%d/logo", organizationID))
//	storage.JoinObjectKey("listings", listingID.String(), uuid.NewString())
//
// A DERIVED key overwrites; a GENERATED one does not. An organization has one logo, so its id
// answers "which object" and a URL already issued resolves to the new picture - right for a logo.
// That is exactly why a listing photo gets a fresh UUID and its key RECORDED on the row: a derived
// key would make two photos on a listing one photo. This type does not choose for you; it only
// makes the key you chose expressible and safe.
//
// Rejection is an *InvalidKeyError rather than a *StorageError: a bad key is a programming error
// at the composition site, not a refusal an end user can act on. The one thing a caller must NOT do
// is pass user input here and let this type be the validation.
//
// The zero ObjectKey is not a valid key; the only way to get one is NewObjectKey, MustObjectKey or
// JoinObjectKey. An ObjectKey is comparable and can be a map key.
type ObjectKey struct {
	value string
}

// NewObjectKey validates value and returns it as a key, or an *InvalidKeyError.
func NewObjectKey(value string) (ObjectKey, error) {
	if value == "" {
		return ObjectKey{}, invalidKey("key must not be empty")
	}
	if !utf8.ValidString(value) {
		return ObjectKey{}, invalidKey("key must be valid UTF-8")
	}
	if units := utf16Length(value); units > MaxKeyLength {
		return ObjectKey{}, invalidKey("key must be at most %d characters, was: %d", MaxKeyLength, units)
	}
	if strings.HasPrefix(value, "/") {
		return ObjectKey{}, invalidKey("key must not start with '/', was: %s", value)
	}
	if strings.Contains(value, `\`) {
		// A backslash is a separator on one platform and an ordinary character in a key on every
		// store. Refusing it stops a Windows-shaped path from becoming a single literal segment that
		// no prefix listing will ever find.
		return ObjectKey{}, invalidKey("key must not contain a backslash, was: %s", value)
	}
	for _, r := range value {
		if isISOControl(r) {
			return ObjectKey{}, invalidKey("key must not contain control characters, found U+%04X", r)
		}
	}
	// strings.Split keeps the trailing empty segment a key like "listings/5/" would otherwise lose,
	// so that case is refused below rather than silently accepted.
	for _, segment := range strings.Split(value, "/") {
		if isBlank(segment) {
			return ObjectKey{}, invalidKey("key must not contain an empty or whitespace-only segment, was: %s", value)
		}
		if segment == "." || segment == ".." {
			return ObjectKey{}, invalidKey("key must not contain a '.' or '..' segment, was: %s", value)
		}
	}
	return ObjectKey{value: value}, nil
}

// MustObjectKey is NewObjectKey for a literal or a value known to be valid; it panics otherwise.
// A key assembled from request input must use NewObjectKey instead.
func MustObjectKey(value string) ObjectKey {
	key, err := NewObjectKey(value)
	if err != nil {
		panic(err)
	}
	return key
}

// JoinObjectKey builds the key from its segments, joined with "/".
//
// The form to prefer when any segment is a value rather than a literal: a segment that itself
// contains a slash produces exactly the same key as if it had been concatenated, so the validation
// still sees - and refuses - a traversal smuggled inside one.
func JoinObjectKey(segments ...string) (ObjectKey, error) {
	if len(segments) == 0 {
		return ObjectKey{}, invalidKey("at least one segment is required")
	}
	return NewObjectKey(strings.Join(segments, "/"))
}

// MustJoinObjectKey is JoinObjectKey for segments known to be valid; it panics otherwise.
func MustJoinObjectKey(segments ...string) ObjectKey {
	key, err := JoinObjectKey(segments...)
	if err != nil {
		panic(err)
	}
	return key
}

// Value is the key itself, exactly as it is sent to the store.
func (k ObjectKey) Value() string { return k.value }

// Prefix is everything before the last "/", or the empty string for a key with no prefix.
func (k ObjectKey) Prefix() string {
	lastSlash := strings.LastIndex(k.value, "/")
	if lastSlash < 0 {
		return ""
	}
	return k.value[:lastSlash]
}

// Compare orders keys by their value, the way Java's String.compareTo does (by UTF-16 code unit),
// so the same set of keys sorts the same in both libraries. It returns a negative number, zero or a
// positive number.
func (k ObjectKey) Compare(other ObjectKey) int {
	a, b := utf16.Encode([]rune(k.value)), utf16.Encode([]rune(other.value))
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return int(a[i]) - int(b[i])
		}
	}
	return len(a) - len(b)
}

// String is the key itself, so a key interpolates into a log line or a message as what it is.
func (k ObjectKey) String() string { return k.value }

func invalidKey(format string, args ...any) error {
	return &InvalidKeyError{Message: fmt.Sprintf(format, args...)}
}

func utf16Length(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// isISOControl is Java's Character.isISOControl: U+0000-U+001F and U+007F-U+009F.
func isISOControl(r rune) bool {
	return r <= 0x1F || (r >= 0x7F && r <= 0x9F)
}

// isBlank is Java's String.isBlank: empty, or nothing but Character.isWhitespace characters. That
// is not unicode.IsSpace: Java excludes the no-break spaces (U+00A0, U+2007, U+202F) and includes
// the ASCII file/group/record/unit separators.
func isBlank(s string) bool {
	for _, r := range s {
		if !isJavaWhitespace(r) {
			return false
		}
	}
	return true
}

func isJavaWhitespace(r rune) bool {
	switch r {
	case ' ', ' ', ' ':
		return false
	case '\t', '\n', '\u000B', '\f', '\r', '\u001C', '\u001D', '\u001E', '\u001F':
		return true
	}
	return unicode.Is(unicode.Zs, r) || r == ' ' || r == ' '
}
