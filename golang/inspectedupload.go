package storage

// InspectedUpload is what an upload turned out to be, once UploadInspector accepted it.
//
// ContentType is the value to store the object under. It comes from the sniffed format, never from
// anything the uploader declared, and that is the whole reason this type exists rather than the
// inspector returning nothing: a caller with only a boolean would go back to the multipart header
// for the content type and undo the check it just passed.
type InspectedUpload struct {
	// Format was read from the leading bytes.
	Format UploadFormat
	// Size is how many bytes.
	Size int
	// Width in pixels, or 0 when the dimensions could not be determined.
	Width int
	// Height in pixels, or 0 when the dimensions could not be determined.
	Height int
}

// ContentType is what to store the object as, and to serve it back with.
func (u InspectedUpload) ContentType() string { return u.Format.ContentType() }

// HasDimensions reports whether Width and Height mean anything.
func (u InspectedUpload) HasDimensions() bool { return u.Width > 0 && u.Height > 0 }

// LongEdge is the dimension a minimum is checked against, or 0 when there are none.
func (u InspectedUpload) LongEdge() int { return max(u.Width, u.Height) }
