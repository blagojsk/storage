package net.simonovski.storage.spring;

import net.simonovski.storage.ObjectStorage;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.context.annotation.Bean;

/**
 * Registers an {@link ObjectStorage} for the case where the real one could not be built.
 *
 * <p>Order of preference, highest first:
 *
 * <ol>
 *   <li>an {@link ObjectStorage} the consumer defined themselves;
 *   <li>{@code S3ObjectStorage}, if the access key and secret key are set and {@code storage-s3} is
 *       on the classpath (its own autoconfiguration is ordered before this one);
 *   <li>whatever {@code storage.mode} says to do about having neither, see {@link StorageMode}.
 * </ol>
 *
 * <p>A bean method and not {@code @ConditionalOnProperty}, because a property that is present and
 * empty ({@code access-key: ${STORAGE_S3_ACCESS_KEY:}}) would satisfy the condition on a machine
 * that never configured storage.
 */
@AutoConfiguration
@EnableConfigurationProperties(StorageProperties.class)
public class StorageAutoConfiguration {

  @Bean
  @ConditionalOnMissingBean(ObjectStorage.class)
  public ObjectStorage objectStorage(final StorageProperties properties) {
    return FallbackStorage.of(properties);
  }
}
