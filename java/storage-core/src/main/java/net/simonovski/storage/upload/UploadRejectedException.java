package net.simonovski.storage.upload;

import net.simonovski.storage.StorageException;

/**
 * An upload was refused before it reached the store. The one exception here a consumer should map,
 * to a 400: an end user caused it. {@link #reason()} and {@link #format()} are what the consumer
 * writes its sentence from; the library ships no product wording.
 */
public class UploadRejectedException extends StorageException {

  /** Why; distinct values because the sentence a user needs differs for each. */
  public enum Reason {

    /** The format is not on the rule's list. {@link #format()} says what it actually was. */
    UNSUPPORTED_FORMAT,

    /**
     * Separate from {@link #UNSUPPORTED_FORMAT} because HEIC is what an iPhone produces by default
     * and the useful message says to export as a JPEG.
     */
    HEIC_UNSUPPORTED,

    /**
     * More bytes than the rule allows, or, raised from the header before any decoding, a declared
     * width×height over {@link UploadRule#maxDecodedPixels()}.
     */
    TOO_LARGE,

    /** Smaller than the rule's minimum long edge; raised only on a dimension actually read. */
    TOO_SMALL,

    /** No bytes at all. Not "a format nothing recognised" — that is {@link #UNSUPPORTED_FORMAT}. */
    UNREADABLE,

    /**
     * The bytes carry the signature of a format this JDK reads but are not a real image of it: the
     * header cannot be read, reads as a non-positive dimension, or the pixels do not decode. See
     * {@link UploadInspector}.
     */
    UNDECODABLE
  }

  private final Reason reason;

  private final UploadFormat format;

  public UploadRejectedException(
      final Reason reason, final UploadFormat format, final String message) {
    super(message);
    this.reason = reason;
    this.format = format;
  }

  public Reason reason() {
    return reason;
  }

  /** What the bytes turned out to be, {@link UploadFormat#UNKNOWN} when nothing matched. */
  public UploadFormat format() {
    return format;
  }
}
