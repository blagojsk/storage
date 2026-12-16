package net.simonovski.storage;

import java.util.Arrays;
import java.util.Objects;

/**
 * What came back out of the store: the bytes, copied in and out, and the content type they were
 * stored under.
 *
 * @param bytes the object's contents
 * @param contentType the media type recorded when it was stored, never the one a caller declared
 */
public record StoredObject(byte[] bytes, String contentType) {

  public StoredObject {
    Objects.requireNonNull(bytes, "bytes must not be null");
    Objects.requireNonNull(contentType, "contentType must not be null");
    bytes = bytes.clone();
  }

  @Override
  public byte[] bytes() {
    return bytes.clone();
  }

  /** How many bytes, without copying them to find out. */
  public int size() {
    return bytes.length;
  }

  /** By value: a record's generated {@code equals} compares an array by identity. */
  @Override
  public boolean equals(final Object other) {
    return other instanceof StoredObject stored
        && contentType.equals(stored.contentType)
        && Arrays.equals(bytes, stored.bytes);
  }

  @Override
  public int hashCode() {
    return 31 * contentType.hashCode() + Arrays.hashCode(bytes);
  }

  /** The size, not the bytes: the generated one would print an array's identity hash. */
  @Override
  public String toString() {
    return "StoredObject[contentType=%s, size=%d]".formatted(contentType, bytes.length);
  }
}
