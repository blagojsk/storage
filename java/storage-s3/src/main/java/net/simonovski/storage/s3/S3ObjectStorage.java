package net.simonovski.storage.s3;

import java.io.InputStream;
import java.net.URI;
import java.net.URISyntaxException;
import java.time.Duration;
import java.util.Objects;
import java.util.function.Supplier;
import net.simonovski.storage.ObjectKey;
import net.simonovski.storage.ObjectNotFoundException;
import net.simonovski.storage.ObjectStorage;
import net.simonovski.storage.StorageAccessException;
import net.simonovski.storage.StorageException;
import net.simonovski.storage.StorageUnavailableException;
import net.simonovski.storage.StoredObject;
import net.simonovski.storage.spring.FallbackStorage;
import net.simonovski.storage.spring.StorageProperties;
import software.amazon.awssdk.auth.credentials.AwsBasicCredentials;
import software.amazon.awssdk.auth.credentials.AwsCredentialsProvider;
import software.amazon.awssdk.auth.credentials.StaticCredentialsProvider;
import software.amazon.awssdk.awscore.exception.AwsErrorDetails;
import software.amazon.awssdk.awscore.retry.AwsRetryStrategy;
import software.amazon.awssdk.core.ResponseBytes;
import software.amazon.awssdk.core.checksums.RequestChecksumCalculation;
import software.amazon.awssdk.core.client.config.ClientOverrideConfiguration;
import software.amazon.awssdk.core.exception.SdkClientException;
import software.amazon.awssdk.core.exception.SdkException;
import software.amazon.awssdk.core.sync.RequestBody;
import software.amazon.awssdk.http.urlconnection.UrlConnectionHttpClient;
import software.amazon.awssdk.regions.Region;
import software.amazon.awssdk.services.s3.S3Client;
import software.amazon.awssdk.services.s3.S3Configuration;
import software.amazon.awssdk.services.s3.model.DeleteObjectRequest;
import software.amazon.awssdk.services.s3.model.GetObjectRequest;
import software.amazon.awssdk.services.s3.model.GetObjectResponse;
import software.amazon.awssdk.services.s3.model.HeadObjectRequest;
import software.amazon.awssdk.services.s3.model.NoSuchKeyException;
import software.amazon.awssdk.services.s3.model.PutObjectRequest;
import software.amazon.awssdk.services.s3.model.S3Exception;
import software.amazon.awssdk.services.s3.presigner.S3Presigner;
import software.amazon.awssdk.services.s3.presigner.model.GetObjectPresignRequest;
import software.amazon.awssdk.services.s3.presigner.model.PresignedGetObjectRequest;

/**
 * {@link ObjectStorage} against an S3-compatible store, over the AWS SDK; see {@link
 * S3Config#endpoint()}.
 *
 * <p>No retries and a bounded call timeout: a caller waiting in a request thread must fail fast
 * with {@link StorageUnavailableException}, and whether to retry is the caller's decision.
 *
 * <p>Thread-safe: the {@link S3Client} and {@link S3Presigner} are, and this class holds no other
 * state.
 */
public final class S3ObjectStorage implements ObjectStorage, AutoCloseable {

  private static final System.Logger LOGGER = System.getLogger(S3ObjectStorage.class.getName());

  // One attempt, so bounded.
  private static final Duration API_CALL_TIMEOUT = Duration.ofSeconds(10);

  private final S3Config config;
  private final S3Client client;
  private final S3Presigner presigner;

  /**
   * Builds the {@link S3Client} and the {@link S3Presigner} from this one config. A SigV4 signature
   * covers the host, so a presigner that disagreed with the client on addressing style would mint
   * URLs that fail to verify.
   */
  public S3ObjectStorage(final S3Config config) {
    this.config = Objects.requireNonNull(config, "config must not be null");

    final AwsCredentialsProvider credentials =
        StaticCredentialsProvider.create(
            AwsBasicCredentials.create(config.accessKey(), config.secretKey()));
    final S3Configuration addressing =
        S3Configuration.builder()
            .pathStyleAccessEnabled(config.pathStyle())
            // PutObject requires a checksum, which the SDK would send as aws-chunked with a
            // trailing CRC32 that an arbitrary S3-compatible store may not speak. With chunking
            // off it sends an ordinary header.
            .chunkedEncodingEnabled(false)
            .build();

    this.client =
        S3Client.builder()
            .endpointOverride(config.endpoint())
            .region(Region.of(config.region()))
            .credentialsProvider(credentials)
            .serviceConfiguration(addressing)
            // Named rather than found by the SDK's classpath scan, so a consumer adding another
            // SDK HTTP client cannot make this ambiguous.
            .httpClient(UrlConnectionHttpClient.create())
            // WHEN_REQUIRED, not the SDK's WHEN_SUPPORTED, so no opportunistic checksum
            // reaches the wire.
            .requestChecksumCalculation(RequestChecksumCalculation.WHEN_REQUIRED)
            .overrideConfiguration(
                ClientOverrideConfiguration.builder()
                    // No retries; retryStrategy replaces the deprecated retryPolicy.
                    .retryStrategy(AwsRetryStrategy.doNotRetry())
                    .apiCallTimeout(API_CALL_TIMEOUT)
                    .apiCallAttemptTimeout(API_CALL_TIMEOUT)
                    .build())
            .build();
    this.presigner =
        S3Presigner.builder()
            .endpointOverride(config.endpoint())
            .region(Region.of(config.region()))
            .credentialsProvider(credentials)
            .serviceConfiguration(addressing)
            .build();
  }

  /**
   * Builds the {@link ObjectStorage} the properties describe: S3 when the access key and secret key
   * are both set, otherwise whatever {@code storage.mode} says, see {@link FallbackStorage}. A
   * blank bucket, region or endpoint with credentials is refused by name.
   */
  public static ObjectStorage fromProperties(final StorageProperties properties) {
    Objects.requireNonNull(properties, "properties must not be null");
    if (!properties.isConfigured()) {
      return FallbackStorage.of(properties);
    }
    final StorageProperties.S3 s3 = properties.getS3();
    S3Config config =
        S3Config.of(
            endpoint(s3.getEndpoint()),
            s3.getRegion(),
            s3.getBucket(),
            s3.getAccessKey(),
            s3.getSecretKey());
    final Duration ttl = s3.getPresignTtl();
    if (ttl != null && !ttl.isZero()) {
      config = config.withPresignTtl(ttl);
    }
    config = config.withPathStyle(s3.isPathStyle());
    // Never the credentials.
    LOGGER.log(
        System.Logger.Level.INFO,
        "Object storage configured: bucket {0} at {1} ({2} addressing)",
        config.bucket(),
        config.endpoint(),
        config.pathStyle() ? "path-style" : "virtual-hosted");
    return new S3ObjectStorage(config);
  }

  @Override
  public void put(final ObjectKey key, final byte[] bytes, final String contentType) {
    Objects.requireNonNull(key, "key must not be null");
    Objects.requireNonNull(bytes, "bytes must not be null");
    Objects.requireNonNull(contentType, "contentType must not be null");
    LOGGER.log(System.Logger.Level.DEBUG, "Storing {0} bytes at {1}", bytes.length, key);
    execute(
        key, () -> client.putObject(putRequest(key, contentType), RequestBody.fromBytes(bytes)));
  }

  @Override
  public void put(
      final ObjectKey key, final InputStream stream, final long length, final String contentType) {
    Objects.requireNonNull(key, "key must not be null");
    Objects.requireNonNull(stream, "stream must not be null");
    Objects.requireNonNull(contentType, "contentType must not be null");
    if (length < 0) {
      throw new IllegalArgumentException("length must not be negative, was: " + length);
    }
    LOGGER.log(System.Logger.Level.DEBUG, "Storing {0} bytes (stream) at {1}", length, key);
    execute(
        key,
        () ->
            client.putObject(
                putRequest(key, contentType), RequestBody.fromInputStream(stream, length)));
  }

  @Override
  public StoredObject get(final ObjectKey key) {
    Objects.requireNonNull(key, "key must not be null");
    LOGGER.log(System.Logger.Level.DEBUG, "Reading {0}", key);
    final ResponseBytes<GetObjectResponse> response =
        execute(
            key,
            () ->
                client.getObjectAsBytes(
                    GetObjectRequest.builder().bucket(config.bucket()).key(key.value()).build()));
    final String contentType = response.response().contentType();
    return new StoredObject(
        response.asByteArray(),
        contentType == null || contentType.isEmpty() ? "application/octet-stream" : contentType);
  }

  @Override
  public boolean exists(final ObjectKey key) {
    Objects.requireNonNull(key, "key must not be null");
    LOGGER.log(System.Logger.Level.DEBUG, "Checking existence of {0}", key);
    try {
      execute(
          key,
          () ->
              client.headObject(
                  HeadObjectRequest.builder().bucket(config.bucket()).key(key.value()).build()));
      return true;
    } catch (final ObjectNotFoundException e) {
      // The port's contract: answer false rather than propagate.
      return false;
    }
  }

  @Override
  public void delete(final ObjectKey key) {
    Objects.requireNonNull(key, "key must not be null");
    LOGGER.log(System.Logger.Level.DEBUG, "Deleting {0}", key);
    try {
      execute(
          key,
          () ->
              client.deleteObject(
                  DeleteObjectRequest.builder().bucket(config.bucket()).key(key.value()).build()));
    } catch (final ObjectNotFoundException e) {
      // Succeeds quietly per {@code ObjectStorage#delete}; some S3-compatible stores answer 404 for
      // a missing key.
    }
  }

  @Override
  public URI presignGet(final ObjectKey key, final Duration ttl) {
    Objects.requireNonNull(key, "key must not be null");
    Objects.requireNonNull(ttl, "ttl must not be null");
    if (ttl.isNegative() || ttl.isZero()) {
      throw new IllegalArgumentException("ttl must be positive, was: " + ttl);
    }
    // Presigning is a local computation, so nothing here throws StorageAccessException or
    // StorageUnavailableException.
    final PresignedGetObjectRequest presigned;
    try {
      presigned =
          presigner.presignGetObject(
              GetObjectPresignRequest.builder()
                  .signatureDuration(ttl)
                  .getObjectRequest(
                      GetObjectRequest.builder().bucket(config.bucket()).key(key.value()).build())
                  .build());
    } catch (final SdkException | IllegalArgumentException e) {
      throw new StorageException("Could not presign " + key + ": " + e.getMessage(), e);
    }
    return URI.create(presigned.url().toString());
  }

  @Override
  public URI presignGet(final ObjectKey key) {
    return presignGet(key, config.presignTtl());
  }

  @Override
  public void close() {
    client.close();
    presigner.close();
  }

  private PutObjectRequest putRequest(final ObjectKey key, final String contentType) {
    return PutObjectRequest.builder()
        .bucket(config.bucket())
        .key(key.value())
        .contentType(contentType)
        .build();
  }

  /**
   * Maps every SDK failure in one place: {@link NoSuchKeyException} and a plain {@link S3Exception}
   * with status 404 (an unparseable error body) to {@link ObjectNotFoundException}; any other
   * {@link S3Exception} to {@link StorageAccessException} with its status and code; and {@link
   * SdkClientException}, which never got an HTTP answer, to {@link StorageUnavailableException}.
   */
  private <T> T execute(final ObjectKey key, final Supplier<T> call) {
    try {
      return call.get();
    } catch (final NoSuchKeyException e) {
      throw new ObjectNotFoundException(key, e);
    } catch (final S3Exception e) {
      if (e.statusCode() == 404) {
        throw new ObjectNotFoundException(key, e);
      }
      throw storageAccessException(e);
    } catch (final SdkClientException e) {
      throw new StorageUnavailableException(
          "Could not reach the object store at " + config.endpoint() + ": " + e.getMessage(), e);
    }
  }

  private static StorageAccessException storageAccessException(final S3Exception e) {
    final AwsErrorDetails details = e.awsErrorDetails();
    // null, not empty, when the response had no S3 error body, such as a proxy's plain 500.
    final String errorCode = details != null ? details.errorCode() : null;
    return new StorageAccessException(
        "S3 request failed with status "
            + e.statusCode()
            + (errorCode != null ? " (" + errorCode + ")" : ""),
        e.statusCode(),
        errorCode,
        e);
  }

  private static URI endpoint(final String value) {
    if (value == null || value.isBlank()) {
      throw new IllegalArgumentException("endpoint must not be blank");
    }
    final URI endpoint;
    try {
      endpoint = new URI(value);
    } catch (final URISyntaxException e) {
      throw new IllegalArgumentException(
          "endpoint must be a URL with a scheme and a host, was: " + quote(value), e);
    }
    if (endpoint.getScheme() == null || endpoint.getHost() == null) {
      throw new IllegalArgumentException(
          "endpoint must be a URL with a scheme and a host, was: " + quote(value));
    }
    return endpoint;
  }

  /** Go's {@code %q}, so both libraries refuse a bad endpoint with the same message. */
  private static String quote(final String value) {
    final StringBuilder out = new StringBuilder("\"");
    value.codePoints().forEach(c -> appendQuoted(out, c));
    return out.append('"').toString();
  }

  private static void appendQuoted(final StringBuilder out, final int c) {
    switch (c) {
      case '"' -> out.append("\\\"");
      case '\\' -> out.append("\\\\");
      case 0x07 -> out.append("\\a");
      case '\b' -> out.append("\\b");
      case '\f' -> out.append("\\f");
      case '\n' -> out.append("\\n");
      case '\r' -> out.append("\\r");
      case '\t' -> out.append("\\t");
      case 0x0b -> out.append("\\v");
      default -> {
        if (isPrintable(c)) {
          out.appendCodePoint(c);
        } else if (c < 0x20 || c == 0x7f) {
          out.append("\\x%02x".formatted(c));
        } else if (c < 0x10000) {
          out.append("\\u%04x".formatted(c));
        } else {
          out.append("\\U%08x".formatted(c));
        }
      }
    }
  }

  // strconv.IsPrint: letters, marks, numbers, punctuation and symbols, plus the ASCII space.
  private static boolean isPrintable(final int c) {
    if (c == ' ') {
      return true;
    }
    return switch (Character.getType(c)) {
      case Character.CONTROL,
          Character.FORMAT,
          Character.SURROGATE,
          Character.PRIVATE_USE,
          Character.UNASSIGNED,
          Character.SPACE_SEPARATOR,
          Character.LINE_SEPARATOR,
          Character.PARAGRAPH_SEPARATOR ->
          false;
      default -> true;
    };
  }
}
