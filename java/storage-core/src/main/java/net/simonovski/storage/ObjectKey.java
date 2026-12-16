package net.simonovski.storage;

import java.util.Arrays;
import java.util.Objects;
import java.util.stream.Collectors;

/**
 * Where an object lives in the bucket: a validated, slash-separated path.
 *
 * <p><b>Build a key from ids the product owns, never from an uploaded filename</b>: a filename is
 * user input, a path traversal and a collision at once. The validation refuses the shapes that make
 * traversal possible, but only as a backstop.
 *
 * <pre>{@code
 * ObjectKey.of("organizations/%d/logo".formatted(organizationId));
 * ObjectKey.join("listings", listingId.toString(), UUID.randomUUID().toString());
 * }</pre>
 *
 * <p>A derived key overwrites and a generated one does not: pick a fresh {@code UUID}, and record
 * it, where two objects must not become one.
 *
 * <p>A bad key is an {@link IllegalArgumentException}, not a {@link StorageException}: it is a
 * programming error at the composition site. Never pass user input here and let this class be the
 * validation.
 *
 * @param value the key itself, exactly as it is sent to the store
 */
public record ObjectKey(String value) implements Comparable<ObjectKey> {

  /** S3's own limit in UTF-8 bytes; counting chars is stricter for non-ASCII and never laxer. */
  public static final int MAX_LENGTH = 1024;

  public ObjectKey {
    Objects.requireNonNull(value, "key must not be null");
    if (value.isEmpty()) {
      throw new IllegalArgumentException("key must not be empty");
    }
    if (hasUnpairedSurrogate(value)) {
      throw new IllegalArgumentException("key must be valid UTF-8");
    }
    if (value.length() > MAX_LENGTH) {
      throw new IllegalArgumentException(
          "key must be at most " + MAX_LENGTH + " characters, was: " + value.length());
    }
    if (value.startsWith("/")) {
      throw new IllegalArgumentException("key must not start with '/', was: " + value);
    }
    if (value.indexOf('\\') >= 0) {
      // A backslash is a separator on one platform and an ordinary character on every store.
      throw new IllegalArgumentException("key must not contain a backslash, was: " + value);
    }
    value
        .chars()
        .filter(Character::isISOControl)
        .findFirst()
        .ifPresent(
            c -> {
              throw new IllegalArgumentException(
                  "key must not contain control characters, found U+%04X".formatted(c));
            });
    // -1 keeps a trailing empty segment, so a key like "listings/5/" is refused.
    for (final String segment : value.split("/", -1)) {
      if (segment.isBlank()) {
        throw new IllegalArgumentException(
            "key must not contain an empty or whitespace-only segment, was: " + value);
      }
      if (segment.equals(".") || segment.equals("..")) {
        throw new IllegalArgumentException(
            "key must not contain a '.' or '..' segment, was: " + value);
      }
    }
  }

  /** The key as one already-composed string. */
  public static ObjectKey of(final String value) {
    return new ObjectKey(value);
  }

  /**
   * The key as its segments joined with {@code /}; a segment containing a slash is still validated
   * as part of the whole.
   */
  public static ObjectKey join(final String... segments) {
    Objects.requireNonNull(segments, "segments must not be null");
    if (segments.length == 0) {
      throw new IllegalArgumentException("at least one segment is required");
    }
    return new ObjectKey(
        Arrays.stream(segments)
            .map(segment -> Objects.requireNonNull(segment, "a segment was null"))
            .collect(Collectors.joining("/")));
  }

  /** Everything before the last {@code /}, or the empty string for a key with no prefix. */
  public String prefix() {
    final int lastSlash = value.lastIndexOf('/');
    return lastSlash < 0 ? "" : value.substring(0, lastSlash);
  }

  @Override
  public int compareTo(final ObjectKey other) {
    return value.compareTo(other.value);
  }

  /** The key itself, so a key interpolates into a log line or a message as what it is. */
  @Override
  public String toString() {
    return value;
  }

  private static boolean hasUnpairedSurrogate(final String value) {
    return value
        .codePoints()
        .anyMatch(c -> c >= Character.MIN_SURROGATE && c <= Character.MAX_SURROGATE);
  }
}
