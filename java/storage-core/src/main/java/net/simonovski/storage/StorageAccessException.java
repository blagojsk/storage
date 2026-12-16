package net.simonovski.storage;

/**
 * The store answered, and the answer was a refusal. Its status and error code are what tell a wrong
 * credential from a missing bucket from a forbidding policy; a 403 is ambiguous by design, as a
 * store will not confirm a bucket to an unauthenticated caller.
 */
public class StorageAccessException extends StorageException {

  private final int statusCode;

  private final String errorCode;

  /**
   * @param statusCode the HTTP status the store answered, or {@code 0} if there was none
   * @param errorCode the provider's own code ({@code AccessDenied}, {@code NoSuchBucket}, …), or
   *     {@code null} if the response carried none
   */
  public StorageAccessException(
      final String message, final int statusCode, final String errorCode, final Throwable cause) {
    super(message, cause);
    this.statusCode = statusCode;
    this.errorCode = errorCode;
  }

  public int statusCode() {
    return statusCode;
  }

  public String errorCode() {
    return errorCode;
  }
}
