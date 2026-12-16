package net.simonovski.storage.upload;

import java.awt.image.BufferedImage;
import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.util.Iterator;
import javax.imageio.ImageIO;
import javax.imageio.ImageReader;
import javax.imageio.stream.ImageInputStream;

/**
 * The door. Reads what an upload actually is and refuses anything an {@link UploadRule} does not
 * allow. Immutable and thread-safe: build one per rule and share it.
 *
 * <pre>{@code
 * UploadRule rule = UploadRule.of(5 * 1024 * 1024, 32, UploadFormat.PNG, UploadFormat.JPEG);
 * UploadInspector inspector = new UploadInspector(rule);
 *
 * InspectedUpload upload = inspector.inspect(bytes);          // throws UploadRejectedException
 * storage.put(key, bytes, upload.contentType());              // never the declared content type
 * }</pre>
 *
 * <p>There is no overload taking a declared content type or a filename, and there will not be: both
 * are written by the uploader.
 *
 * <p>Dimensions come from the header via an {@link ImageReader}, never from {@code ImageIO.read}
 * directly, so a header that lies about its size is caught by {@link UploadRule#maxDecodedPixels()}
 * before anything allocates for its pixels. {@code ImageIO.read} runs after that, only to prove the
 * bytes decode. A format with no reader on this JDK (PDF, WEBP, HEIC, AVIF) reaches neither check.
 */
public class UploadInspector {

  private final UploadRule rule;

  public UploadInspector(final UploadRule rule) {
    this.rule = java.util.Objects.requireNonNull(rule, "rule must not be null");
  }

  public UploadRule rule() {
    return rule;
  }

  /**
   * Reads the bytes and either describes them or refuses them, in the order size, format,
   * dimensions and minimum edge, megapixel bound, decode. The order is by cost: an oversized upload
   * is refused before a reader touches it, and a lying header before {@code ImageIO.read} allocates
   * for it.
   *
   * <p>The last two run only when {@link InspectedUpload#hasDimensions()}; a format this JDK reads
   * whose header cannot be read is refused {@code UNDECODABLE} at the dimension step.
   *
   * @throws UploadRejectedException with a {@link UploadRejectedException.Reason} and the detected
   *     format
   */
  public InspectedUpload inspect(final byte[] bytes) {
    if (bytes == null || bytes.length == 0) {
      throw new UploadRejectedException(
          UploadRejectedException.Reason.UNREADABLE, UploadFormat.UNKNOWN, "The file is empty.");
    }
    if (bytes.length > rule.maxBytes()) {
      throw new UploadRejectedException(
          UploadRejectedException.Reason.TOO_LARGE,
          UploadFormat.UNKNOWN,
          "The file is %d bytes; at most %d are allowed.".formatted(bytes.length, rule.maxBytes()));
    }
    final UploadFormat format = UploadFormat.sniff(bytes);
    if (!rule.allows(format)) {
      throw refuseFormat(format);
    }
    final int[] dimensions = readDimensions(bytes, format);
    final InspectedUpload upload =
        new InspectedUpload(format, bytes.length, dimensions[0], dimensions[1]);
    if (upload.hasDimensions()) {
      if (upload.longEdge() < rule.minLongEdge()) {
        throw new UploadRejectedException(
            UploadRejectedException.Reason.TOO_SMALL,
            format,
            "The image is %d×%d; its longest side must be at least %d pixels."
                .formatted(upload.width(), upload.height(), rule.minLongEdge()));
      }
      final long declaredPixels = (long) upload.width() * (long) upload.height();
      if (declaredPixels > rule.maxDecodedPixels()) {
        throw new UploadRejectedException(
            UploadRejectedException.Reason.TOO_LARGE,
            format,
            ("The image declares %d×%d — %d pixels; at most %d are allowed before it is decoded.")
                .formatted(
                    upload.width(), upload.height(), declaredPixels, rule.maxDecodedPixels()));
      }
      ensureDecodable(bytes, format);
    }
    return upload;
  }

  /**
   * Proves the pixels the header describes decode, from a fresh stream, as the measuring reader
   * consumed its own.
   */
  private static void ensureDecodable(final byte[] bytes, final UploadFormat format) {
    final BufferedImage decoded;
    try {
      decoded = ImageIO.read(new ByteArrayInputStream(bytes));
    } catch (final IOException | RuntimeException e) {
      // A corrupt raster reaches here as an IOException or, from some plugins, as an unchecked
      // exception; either way it is not a real image.
      throw undecodable(format);
    }
    if (decoded == null) {
      throw undecodable(format);
    }
  }

  private static UploadRejectedException undecodable(final UploadFormat format) {
    return new UploadRejectedException(
        UploadRejectedException.Reason.UNDECODABLE,
        format,
        "The file is not a decodable %s.".formatted(format));
  }

  /** HEIC gets its own sentence; the rest share one listing what is allowed. */
  private UploadRejectedException refuseFormat(final UploadFormat format) {
    if (format == UploadFormat.HEIC) {
      return new UploadRejectedException(
          UploadRejectedException.Reason.HEIC_UNSUPPORTED,
          format,
          "HEIC photos are not supported — an iPhone produces them by default. Export the"
              + " photo as a JPEG and upload that.");
    }
    return new UploadRejectedException(
        UploadRejectedException.Reason.UNSUPPORTED_FORMAT,
        format,
        "The file is %s; allowed: %s."
            .formatted(
                format == UploadFormat.UNKNOWN ? "not a recognised format" : format,
                rule.allowed().stream()
                    .map(Enum::name)
                    .sorted()
                    .collect(java.util.stream.Collectors.joining(", "))));
  }

  /**
   * The header only: {@code {0, 0}} when this JDK has no reader for the sniffed format, which
   * passes unmeasured, and {@code UNDECODABLE} when it has one and these bytes yield no header or a
   * non-positive dimension.
   *
   * <p>Asked by format, not by whether a reader recognised the bytes: the PNG reader wants all
   * eight signature bytes where the sniffer needs four.
   */
  private static int[] readDimensions(final byte[] bytes, final UploadFormat format) {
    if (!ImageIO.getImageReadersByMIMEType(format.contentType()).hasNext()) {
      return new int[] {0, 0};
    }
    try (ImageInputStream input = ImageIO.createImageInputStream(new ByteArrayInputStream(bytes))) {
      final Iterator<ImageReader> readers = input == null ? null : ImageIO.getImageReaders(input);
      if (readers == null || !readers.hasNext()) {
        throw undecodable(format);
      }
      final ImageReader reader = readers.next();
      try {
        reader.setInput(input);
        final int width = reader.getWidth(0);
        final int height = reader.getHeight(0);
        if (width <= 0 || height <= 0) {
          throw undecodable(format);
        }
        return new int[] {width, height};
      } catch (final IOException | RuntimeException e) {
        // A truncated or malformed header reaches here as an IOException, or as an
        // IndexOutOfBounds from a format plugin.
        throw undecodable(format);
      } finally {
        reader.dispose();
      }
    } catch (final IOException e) {
      throw undecodable(format);
    }
  }
}
