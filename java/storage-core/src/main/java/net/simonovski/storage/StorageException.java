package net.simonovski.storage;

/**
 * Everything this library throws at runtime, unchecked. An invalid {@link ObjectKey} is not one of
 * these.
 */
public class StorageException extends RuntimeException {

  public StorageException(final String message) {
    super(message);
  }

  public StorageException(final String message, final Throwable cause) {
    super(message, cause);
  }
}
