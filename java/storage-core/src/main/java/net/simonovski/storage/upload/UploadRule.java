package net.simonovski.storage.upload;

import java.util.Arrays;
import java.util.EnumSet;
import java.util.Objects;
import java.util.Set;

/**
 * What an upload is allowed to be: which formats, how large, and how small. Build it once and hand
 * the same instance to every upload endpoint. No defaults: the limits are a product's policy.
 *
 * @param allowed the formats an upload may be; must not be empty. {@link UploadFormat#UNKNOWN}
 *     means "whatever nothing recognised"
 * @param maxBytes the largest upload accepted, in bytes; must be positive. Keep a transport limit
 *     above it, or the container refuses first with a generic failure
 * @param minLongEdge the smallest acceptable long edge in pixels, or {@code 0} for no minimum
 * @param maxDecodedPixels the largest {@code width × height} a header may declare before {@link
 *     UploadInspector} decodes it; must be positive. {@code ImageIO.read} allocates for the
 *     declared pixels before verifying any, so a small file could otherwise cost gigabytes
 */
public record UploadRule(
    Set<UploadFormat> allowed, long maxBytes, int minLongEdge, long maxDecodedPixels) {

  /** 50 megapixels: above any real photo, far below what a bomb declares. */
  public static final long DEFAULT_MAX_DECODED_PIXELS = 50_000_000L;

  public UploadRule {
    Objects.requireNonNull(allowed, "allowed must not be null");
    if (allowed.isEmpty()) {
      throw new IllegalArgumentException("at least one allowed format is required");
    }
    if (maxBytes <= 0) {
      throw new IllegalArgumentException("maxBytes must be positive, was: " + maxBytes);
    }
    if (minLongEdge < 0) {
      throw new IllegalArgumentException("minLongEdge must not be negative, was: " + minLongEdge);
    }
    if (maxDecodedPixels <= 0) {
      throw new IllegalArgumentException(
          "maxDecodedPixels must be positive, was: " + maxDecodedPixels);
    }
    // Copied so a caller's mutable set cannot change the rule after it is built.
    allowed = Set.copyOf(EnumSet.copyOf(allowed));
  }

  /**
   * The readable form at a call site: {@code UploadRule.of(5 * 1024 * 1024, 32, PNG, JPEG)}, with
   * {@link #DEFAULT_MAX_DECODED_PIXELS}.
   */
  public static UploadRule of(
      final long maxBytes, final int minLongEdge, final UploadFormat... allowed) {
    Objects.requireNonNull(allowed, "allowed must not be null");
    return new UploadRule(
        Arrays.stream(allowed)
            .map(format -> Objects.requireNonNull(format, "a format was null"))
            .collect(java.util.stream.Collectors.toUnmodifiableSet()),
        maxBytes,
        minLongEdge,
        DEFAULT_MAX_DECODED_PIXELS);
  }

  public boolean allows(final UploadFormat format) {
    return allowed.contains(format);
  }
}
