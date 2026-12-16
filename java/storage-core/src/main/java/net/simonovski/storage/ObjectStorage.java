package net.simonovski.storage;

import java.io.InputStream;
import java.net.URI;
import java.time.Duration;

/**
 * Somewhere to keep bytes that are not in the database: a {@link ObjectKey key}, bytes and a
 * content type, and no domain type.
 *
 * <p>Reads are presigned ({@link #presignGet}) so a browser fetches directly; writes go through the
 * server so it can inspect the bytes first, see {@link
 * net.simonovski.storage.upload.UploadInspector}.
 *
 * <p>Delete the row first and the object after the commit, see {@link
 * net.simonovski.storage.tx.AfterCommit}: a failed delete then leaks an object instead of leaving a
 * row pointing at nothing.
 */
public interface ObjectStorage {

  /**
   * Stores the bytes under {@code key}, replacing anything already there.
   *
   * @param contentType what a browser will be told this is when it fetches it back; take it from
   *     {@link net.simonovski.storage.upload.InspectedUpload#contentType()} rather than from
   *     whatever the uploader declared
   */
  void put(ObjectKey key, byte[] bytes, String contentType);

  /**
   * The same, from a stream of known length, which an S3 {@code PUT} needs up front. The stream is
   * read once and not closed.
   */
  void put(ObjectKey key, InputStream stream, long length, String contentType);

  /**
   * The bytes stored under {@code key}, for the server's own use; a browser should be given {@link
   * #presignGet}.
   *
   * @throws ObjectNotFoundException when nothing is stored under that key
   */
  StoredObject get(ObjectKey key);

  /**
   * Whether anything is stored under {@code key}, by a {@code HEAD}. Worth its round trip only for
   * a derived key; a key recorded on a row is there by construction.
   */
  boolean exists(ObjectKey key);

  /** Removes the object. Succeeds quietly if it is already gone, so a retry is safe. */
  void delete(ObjectKey key);

  /**
   * A URL a browser can fetch the object from directly, valid for {@code ttl}. The URL is a bearer
   * token: mint it only after the access checks, and keep the ttl short.
   */
  URI presignGet(ObjectKey key, Duration ttl);

  /** The same, for the implementation's own configured lifetime. */
  URI presignGet(ObjectKey key);
}
