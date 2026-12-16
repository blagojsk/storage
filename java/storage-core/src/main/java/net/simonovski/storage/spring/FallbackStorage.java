package net.simonovski.storage.spring;

import java.util.Objects;
import net.simonovski.storage.ObjectStorage;
import net.simonovski.storage.StorageUnavailableException;
import net.simonovski.storage.UnavailableObjectStorage;

/**
 * What to do when no real {@link ObjectStorage} could be built, usable without Spring: {@link
 * StorageMode#REQUIRED} throws {@link StorageUnavailableException}, {@link StorageMode#OPTIONAL}
 * logs a warning and returns an {@link UnavailableObjectStorage}.
 *
 * <p>Credentials set with only the core module means the S3 artifact is missing, and the message
 * says so.
 */
public final class FallbackStorage {

  private static final System.Logger LOGGER = System.getLogger(FallbackStorage.class.getName());

  private FallbackStorage() {}

  public static ObjectStorage of(final StorageProperties properties) {
    Objects.requireNonNull(properties, "properties must not be null");
    final String problem = describeWhatIsMissing(properties);
    if (properties.getMode() == StorageMode.REQUIRED) {
      throw new StorageUnavailableException(problem);
    }
    LOGGER.log(System.Logger.Level.WARNING, problem);
    return new UnavailableObjectStorage(problem);
  }

  private static String describeWhatIsMissing(final StorageProperties properties) {
    if (properties.isConfigured()) {
      return "Object storage credentials are set but no ObjectStorage could be built. Add the"
          + " net.simonovski:storage-s3 artifact to the classpath — the S3 adapter"
          + " lives in its own module.";
    }
    return "Object storage is not configured. Set storage.s3.access-key and"
        + " storage.s3.secret-key (STORAGE_S3_ACCESS_KEY and STORAGE_S3_SECRET_KEY), along"
        + " with storage.s3.endpoint, storage.s3.region and storage.s3.bucket. The bucket"
        + " must already exist; this library never creates one.";
  }
}
