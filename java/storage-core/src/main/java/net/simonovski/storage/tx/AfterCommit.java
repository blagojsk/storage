package net.simonovski.storage.tx;

import java.util.Objects;
import net.simonovski.storage.ObjectKey;
import net.simonovski.storage.ObjectStorage;
import org.springframework.transaction.support.TransactionSynchronization;
import org.springframework.transaction.support.TransactionSynchronizationManager;

/**
 * Deletes an object once the transaction that dropped its row has committed.
 *
 * <p>Delete the row first and the object after the commit: a rolled-back transaction would
 * otherwise leave a row pointing at bytes that are gone, whereas a failed delete only leaks an
 * object.
 *
 * <pre>{@code
 * @Transactional
 * public void removePhoto(final Long photoId) {
 *     ListingPhoto photo = photos.findById(photoId).orElseThrow();
 *     photos.delete(photo);
 *     AfterCommit.delete(storage, ObjectKey.of(photo.getObjectKey()));
 * }
 * }</pre>
 *
 * <p>Needs {@code spring-tx}, which is optional in this artifact.
 */
public final class AfterCommit {

  private static final System.Logger LOGGER = System.getLogger(AfterCommit.class.getName());

  /**
   * Registers the delete against the current transaction, or performs it now if there is none.
   *
   * <p>A failure after the commit is logged, not thrown: the caller's work already succeeded.
   */
  public static void delete(final ObjectStorage storage, final ObjectKey key) {
    Objects.requireNonNull(storage, "storage must not be null");
    Objects.requireNonNull(key, "key must not be null");
    if (!TransactionSynchronizationManager.isSynchronizationActive()) {
      storage.delete(key);
      return;
    }
    TransactionSynchronizationManager.registerSynchronization(
        new TransactionSynchronization() {
          @Override
          public void afterCommit() {
            try {
              storage.delete(key);
            } catch (final RuntimeException e) {
              LOGGER.log(
                  System.Logger.Level.WARNING,
                  "Could not delete "
                      + key
                      + " after commit; the object is now"
                      + " unreferenced and must be cleaned up out of band",
                  e);
            }
          }
        });
  }

  private AfterCommit() {}
}
