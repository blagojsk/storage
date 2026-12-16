package net.simonovski.storage.s3;

import java.net.URI;
import java.time.Duration;
import java.util.Objects;

/**
 * What {@link S3ObjectStorage} needs to reach an S3-compatible store: where it is, which bucket,
 * and a credential. The {@code endpoint} alone decides which store is reached.
 *
 * <p>{@link #toString()} redacts the secret key.
 *
 * @param endpoint the service endpoint, with its scheme; required
 * @param region the signing region; required
 * @param bucket the bucket this config writes beneath; required, and expected to already exist
 * @param accessKey required
 * @param secretKey required; never logged
 * @param presignTtl how long a presigned read stays valid when a caller names no lifetime; defaults
 *     to fifteen minutes; must be positive
 * @param pathStyle path-style addressing ({@code endpoint/bucket/key}) instead of virtual-hosted
 *     ({@code bucket.endpoint/key}); defaults to {@code false}, as Hetzner and AWS need
 *     virtual-hosted for presigned URLs
 */
public record S3Config(
    URI endpoint,
    String region,
    String bucket,
    String accessKey,
    String secretKey,
    Duration presignTtl,
    boolean pathStyle) {

  private static final Duration DEFAULT_PRESIGN_TTL = Duration.ofMinutes(15);

  public S3Config {
    Objects.requireNonNull(endpoint, "endpoint must not be null");
    region = required(region, "region");
    // A blank bucket fails here, by name, not as a 403 from the store.
    bucket = required(bucket, "bucket");
    accessKey = required(accessKey, "accessKey");
    secretKey = required(secretKey, "secretKey");
    presignTtl = presignTtl == null ? DEFAULT_PRESIGN_TTL : presignTtl;
    if (presignTtl.isNegative() || presignTtl.isZero()) {
      throw new IllegalArgumentException("presignTtl must be positive, was: " + presignTtl);
    }
  }

  /** The minimum a config needs; {@code presignTtl} and {@code pathStyle} take their defaults. */
  public static S3Config of(
      final URI endpoint,
      final String region,
      final String bucket,
      final String accessKey,
      final String secretKey) {
    return new S3Config(endpoint, region, bucket, accessKey, secretKey, null, false);
  }

  public S3Config withPresignTtl(final Duration presignTtl) {
    return new S3Config(endpoint, region, bucket, accessKey, secretKey, presignTtl, pathStyle);
  }

  public S3Config withPathStyle(final boolean pathStyle) {
    return new S3Config(endpoint, region, bucket, accessKey, secretKey, presignTtl, pathStyle);
  }

  @Override
  public String toString() {
    return ("S3Config[endpoint=%s, region=%s, bucket=%s, accessKey=%s, secretKey=<redacted>,"
            + " presignTtl=%s, pathStyle=%s]")
        .formatted(endpoint, region, bucket, accessKey, presignTtl, pathStyle);
  }

  private static String required(final String value, final String field) {
    Objects.requireNonNull(value, field + " must not be null");
    if (value.isBlank()) {
      throw new IllegalArgumentException(field + " must not be blank");
    }
    return value;
  }
}
