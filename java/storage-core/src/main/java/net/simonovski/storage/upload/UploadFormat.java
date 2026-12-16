package net.simonovski.storage.upload;

import java.nio.charset.StandardCharsets;
import java.util.Locale;
import java.util.Set;

/**
 * A format this library can recognise from an upload's leading bytes. Recognising a format and
 * accepting it are different things: {@link UploadRule} decides what may be uploaded, and knowing
 * what it is lets a refusal say "that is a HEIC, export it as a JPEG".
 */
public enum UploadFormat {

  /** {@code 89 50 4E 47}. */
  PNG("image/png"),

  /** {@code FF D8 FF}. Only the SOI marker and the first byte of the next one are checked. */
  JPEG("image/jpeg"),

  /** {@code GIF8}, covering both {@code GIF87a} and {@code GIF89a}. */
  GIF("image/gif"),

  /** {@code RIFF} at 0 and {@code WEBP} at 8. */
  WEBP("image/webp"),

  /** {@code BM}. Two bytes, so it is checked last among the fixed signatures. */
  BMP("image/bmp"),

  /** {@code II*\0} little-endian or {@code MM\0*} big-endian. */
  TIFF("image/tiff"),

  /** {@code %PDF}. Not an image, and recognised precisely so a refusal can say which it is. */
  PDF("application/pdf"),

  /**
   * ISO base media with a HEIF brand, which is what an iPhone produces by default. Named apart
   * because no browser displays it, see {@link UploadRejectedException.Reason#HEIC_UNSUPPORTED}.
   */
  HEIC("image/heic"),

  /** ISO base media with an AVIF brand. */
  AVIF("image/avif"),

  /** Nothing recognised it. Its content type is {@code application/octet-stream}. */
  UNKNOWN("application/octet-stream");

  /**
   * The brands that mean HEIF; {@code mif1} and {@code msf1} are the generic image brands, and a
   * photo carrying one still opens nowhere a JPEG opens.
   */
  private static final Set<String> HEIC_BRANDS =
      Set.of("heic", "heix", "heim", "heis", "hevc", "hevx", "mif1", "msf1");

  private static final Set<String> AVIF_BRANDS = Set.of("avif", "avis");

  private final String contentType;

  UploadFormat(final String contentType) {
    this.contentType = contentType;
  }

  /** The media type to store the object under and serve it back with. */
  public String contentType() {
    return contentType;
  }

  /**
   * What these bytes actually are, read from the leading magic bytes, never from a declared content
   * type or a filename extension.
   *
   * <p>Each signature checks only the bytes it needs: a twelve-byte floor, WebP's, would make a
   * valid eight-byte PNG stub {@link #UNKNOWN}.
   */
  public static UploadFormat sniff(final byte[] bytes) {
    if (bytes == null) {
      return UNKNOWN;
    }
    if (startsWith(bytes, 0x89, 'P', 'N', 'G')) {
      return PNG;
    }
    if (startsWith(bytes, 0xFF, 0xD8, 0xFF)) {
      return JPEG;
    }
    if (startsWith(bytes, 'G', 'I', 'F', '8')) {
      return GIF;
    }
    if (startsWith(bytes, '%', 'P', 'D', 'F')) {
      return PDF;
    }
    if (startsWith(bytes, 'I', 'I', 0x2A, 0x00) || startsWith(bytes, 'M', 'M', 0x00, 0x2A)) {
      return TIFF;
    }
    if (bytes.length >= 12
        && startsWith(bytes, 'R', 'I', 'F', 'F')
        && bytes[8] == 'W'
        && bytes[9] == 'E'
        && bytes[10] == 'B'
        && bytes[11] == 'P') {
      return WEBP;
    }
    final UploadFormat isoBaseMedia = sniffIsoBaseMedia(bytes);
    if (isoBaseMedia != UNKNOWN) {
      return isoBaseMedia;
    }
    // Last: 'B','M' is common enough as the start of another file that a longer signature must
    // have had its chance first.
    if (startsWith(bytes, 'B', 'M')) {
      return BMP;
    }
    return UNKNOWN;
  }

  /**
   * {@code ....ftyp} then a four-character brand, the container HEIC and AVIF share; the marker is
   * at offset 4 as the first four bytes are the box size.
   */
  private static UploadFormat sniffIsoBaseMedia(final byte[] bytes) {
    if (bytes.length < 12
        || bytes[4] != 'f'
        || bytes[5] != 't'
        || bytes[6] != 'y'
        || bytes[7] != 'p') {
      return UNKNOWN;
    }
    final String brand =
        new String(bytes, 8, 4, StandardCharsets.US_ASCII).toLowerCase(Locale.ROOT);
    if (HEIC_BRANDS.contains(brand)) {
      return HEIC;
    }
    return AVIF_BRANDS.contains(brand) ? AVIF : UNKNOWN;
  }

  private static boolean startsWith(final byte[] bytes, final int... signature) {
    if (bytes.length < signature.length) {
      return false;
    }
    for (int i = 0; i < signature.length; i++) {
      if (bytes[i] != (byte) signature[i]) {
        return false;
      }
    }
    return true;
  }
}
