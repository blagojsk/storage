package net.simonovski.storage;

/**
 * Nothing is stored under this key; usually a fault, as a row's key is written before the row and
 * deleted only after its commit. {@link ObjectStorage#exists} is the way to ask.
 */
public class ObjectNotFoundException extends StorageException {

  private final ObjectKey key;

  public ObjectNotFoundException(final ObjectKey key, final Throwable cause) {
    super("No object at " + key, cause);
    this.key = key;
  }

  public ObjectKey key() {
    return key;
  }
}
