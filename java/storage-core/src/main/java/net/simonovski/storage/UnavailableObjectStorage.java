package net.simonovski.storage;

import java.io.InputStream;
import java.net.URI;
import java.time.Duration;
import java.util.Objects;

/**
 * Installed in {@code optional} mode when no credentials are configured: every call, {@link
 * #exists} and {@link #delete} included, refuses with {@link StorageUnavailableException}.
 *
 * <p>Answering "no logo" would make an unconfigured deployment indistinguishable from an empty
 * bucket; a consumer that wants the soft answer catches the exception at its own call site.
 */
public class UnavailableObjectStorage implements ObjectStorage {

  private final String message;

  /** With the library's own message, which names the two properties. */
  public UnavailableObjectStorage() {
    this(
        "Object storage is not configured. Set storage.s3.access-key and"
            + " storage.s3.secret-key. The bucket must already exist; this library"
            + " never creates one.");
  }

  /** With the consumer's message, which can name its own environment variables. */
  public UnavailableObjectStorage(final String message) {
    this.message = Objects.requireNonNull(message, "message must not be null");
  }

  @Override
  public void put(final ObjectKey key, final byte[] bytes, final String contentType) {
    throw refuse();
  }

  @Override
  public void put(
      final ObjectKey key, final InputStream stream, final long length, final String contentType) {
    throw refuse();
  }

  @Override
  public StoredObject get(final ObjectKey key) {
    throw refuse();
  }

  @Override
  public boolean exists(final ObjectKey key) {
    throw refuse();
  }

  @Override
  public void delete(final ObjectKey key) {
    throw refuse();
  }

  @Override
  public URI presignGet(final ObjectKey key, final Duration ttl) {
    throw refuse();
  }

  @Override
  public URI presignGet(final ObjectKey key) {
    throw refuse();
  }

  private StorageUnavailableException refuse() {
    return new StorageUnavailableException(message);
  }
}
