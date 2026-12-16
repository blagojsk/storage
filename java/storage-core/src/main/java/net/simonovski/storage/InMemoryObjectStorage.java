package net.simonovski.storage;

import java.io.IOException;
import java.io.InputStream;
import java.io.UncheckedIOException;
import java.net.URI;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.Collections;
import java.util.Map;
import java.util.Objects;
import java.util.Optional;
import java.util.Set;
import java.util.TreeSet;
import java.util.concurrent.ConcurrentHashMap;

/**
 * Object storage for a consumer's own tests: a map. It cannot prove that a real store's presigned
 * URL works or that the bucket's CORS is set. Thread-safe.
 */
public class InMemoryObjectStorage implements ObjectStorage {

  /** The host presigned URLs point at; it never resolves, so a test that follows one fails. */
  public static final String PRESIGN_HOST = "https://storage.invalid";

  private static final Duration DEFAULT_PRESIGN_TTL = Duration.ofMinutes(15);

  private final Map<ObjectKey, StoredObject> objects = new ConcurrentHashMap<>();

  private final Duration presignTtl;

  public InMemoryObjectStorage() {
    this(DEFAULT_PRESIGN_TTL);
  }

  /** For a consumer asserting that its own configured lifetime reaches {@link #presignGet}. */
  public InMemoryObjectStorage(final Duration presignTtl) {
    this.presignTtl = Objects.requireNonNull(presignTtl, "presignTtl must not be null");
  }

  @Override
  public void put(final ObjectKey key, final byte[] bytes, final String contentType) {
    objects.put(key, new StoredObject(bytes, contentType));
  }

  @Override
  public void put(
      final ObjectKey key, final InputStream stream, final long length, final String contentType) {
    if (length < 0 || length > Integer.MAX_VALUE) {
      throw new IllegalArgumentException(
          "length must be between 0 and %d, was: %d".formatted(Integer.MAX_VALUE, length));
    }
    final byte[] bytes;
    try {
      // Exactly `length` bytes: reading to the end would accept a wrong length
      // that a real store refuses.
      bytes = stream.readNBytes((int) length);
    } catch (final IOException e) {
      throw new UncheckedIOException(e);
    }
    if (bytes.length < length) {
      throw new IllegalArgumentException(
          "stream ended after %d bytes, %d were declared".formatted(bytes.length, length));
    }
    objects.put(key, new StoredObject(bytes, contentType));
  }

  @Override
  public StoredObject get(final ObjectKey key) {
    return Optional.ofNullable(objects.get(key))
        .orElseThrow(() -> new ObjectNotFoundException(key, null));
  }

  @Override
  public boolean exists(final ObjectKey key) {
    return objects.containsKey(key);
  }

  @Override
  public void delete(final ObjectKey key) {
    objects.remove(key);
  }

  @Override
  public URI presignGet(final ObjectKey key, final Duration ttl) {
    // Shaped like a real URL and stable for a key and ttl, so a test can assert the whole URL.
    return URI.create(
        "%s/%s?X-Amz-Expires=%d&X-Amz-Signature=in-memory"
            .formatted(PRESIGN_HOST, encodePath(key), ttl.toSeconds()));
  }

  @Override
  public URI presignGet(final ObjectKey key) {
    return presignGet(key, presignTtl);
  }

  /** Every key currently held, in key order, for a test that asserts nothing was left behind. */
  public Set<ObjectKey> keys() {
    return Collections.unmodifiableSortedSet(new TreeSet<>(objects.keySet()));
  }

  public int size() {
    return objects.size();
  }

  /** Forgets everything, so one test's objects are not visible to the next. */
  public void clear() {
    objects.clear();
  }

  private static String encodePath(final ObjectKey key) {
    // Per segment: URLEncoder would encode the separators, and its '+' for a space
    // is not path encoding.
    return String.join(
        "/",
        java.util.Arrays.stream(key.value().split("/"))
            .map(segment -> URLEncoder.encode(segment, StandardCharsets.UTF_8))
            .map(segment -> segment.replace("+", "%20"))
            .toList());
  }
}
