package net.simonovski.storage.spring;

import java.time.Duration;
import org.springframework.boot.context.properties.ConfigurationProperties;

/**
 * The whole {@code storage.*} property namespace, in one class, including the S3 keys that only
 * {@code storage-s3} reads, so an operator need not know which jar owns which key.
 *
 * <p>Nothing has a vendor default but {@link S3#getPresignTtl()} and {@link S3#isPathStyle()}: a
 * defaulted endpoint, region or bucket would sign requests for somewhere nobody chose.
 */
@ConfigurationProperties(prefix = "storage")
public class StorageProperties {

  /** What to do with no credentials. See {@link StorageMode}. */
  private StorageMode mode = StorageMode.REQUIRED;

  private final S3 s3 = new S3();

  /**
   * Whether object storage is usable. The credentials, and nothing else, decide this: a bucket
   * named without a secret key is a failure that names the missing piece, not a fallback. A blank
   * bucket with credentials is refused by {@code S3Config}.
   */
  public boolean isConfigured() {
    return !s3.getAccessKey().isBlank() && !s3.getSecretKey().isBlank();
  }

  public StorageMode getMode() {
    return mode;
  }

  public void setMode(final StorageMode mode) {
    this.mode = mode;
  }

  public S3 getS3() {
    return s3;
  }

  /** {@code storage.s3.*} — the coordinates of an S3-compatible store. */
  public static class S3 {

    /**
     * The service endpoint, with its scheme; the region is usually the same location code, e.g.
     * {@code https://nbg1.your-objectstorage.com} with {@code nbg1}.
     */
    private String endpoint = "";

    /** The signing region. An S3 signature covers it, so a wrong one fails at the store. */
    private String region = "";

    /**
     * Created and configured by hand and expected to exist, CORS policy included; this library
     * never creates or deletes a bucket.
     */
    private String bucket = "";

    /** Presence selects S3. Never logged. */
    private String accessKey = "";

    /** Never logged. */
    private String secretKey = "";

    /**
     * How long a presigned read stays valid when a caller names no lifetime. Short on purpose: the
     * URL is a bearer token.
     */
    private Duration presignTtl = Duration.ofMinutes(15);

    /**
     * Path-style addressing ({@code endpoint/bucket/key}) instead of virtual-hosted ({@code
     * bucket.endpoint/key}). False, as Hetzner and AWS need virtual-hosted for presigned URLs; true
     * is for MinIO.
     */
    private boolean pathStyle;

    public String getEndpoint() {
      return endpoint;
    }

    public void setEndpoint(final String endpoint) {
      this.endpoint = endpoint;
    }

    public String getRegion() {
      return region;
    }

    public void setRegion(final String region) {
      this.region = region;
    }

    public String getBucket() {
      return bucket;
    }

    public void setBucket(final String bucket) {
      this.bucket = bucket;
    }

    public String getAccessKey() {
      return accessKey;
    }

    public void setAccessKey(final String accessKey) {
      this.accessKey = accessKey;
    }

    public String getSecretKey() {
      return secretKey;
    }

    public void setSecretKey(final String secretKey) {
      this.secretKey = secretKey;
    }

    public Duration getPresignTtl() {
      return presignTtl;
    }

    public void setPresignTtl(final Duration presignTtl) {
      this.presignTtl = presignTtl;
    }

    public boolean isPathStyle() {
      return pathStyle;
    }

    public void setPathStyle(final boolean pathStyle) {
      this.pathStyle = pathStyle;
    }
  }
}
