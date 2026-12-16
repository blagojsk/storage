package net.simonovski.storage.spring;

/**
 * What an application without storage credentials should do. The consumers of this library
 * disagree, so it is a mode, not a default.
 */
public enum StorageMode {

  /**
   * No credentials means the application does not start. The default: a misconfiguration fails at
   * deploy time, naming the missing properties.
   */
  REQUIRED,

  /**
   * No credentials means an {@link net.simonovski.storage.UnavailableObjectStorage}, and every
   * storage call refuses at request time.
   *
   * <p>For a product whose assets are decorative; revisit it once something the product cannot
   * render without lives in the bucket.
   */
  OPTIONAL
}
