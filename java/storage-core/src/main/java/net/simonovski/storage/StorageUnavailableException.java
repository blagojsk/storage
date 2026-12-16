package net.simonovski.storage;

/**
 * Storage is not configured, or the configured store cannot be reached.
 *
 * <p>In {@code required} mode the autoconfiguration throws it at startup; in {@code optional} mode
 * {@link UnavailableObjectStorage} throws it per call.
 */
public class StorageUnavailableException extends StorageException {

  public StorageUnavailableException(final String message) {
    super(message);
  }

  public StorageUnavailableException(final String message, final Throwable cause) {
    super(message, cause);
  }
}
