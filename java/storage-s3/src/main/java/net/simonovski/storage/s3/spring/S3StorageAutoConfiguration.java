package net.simonovski.storage.s3.spring;

import net.simonovski.storage.ObjectStorage;
import net.simonovski.storage.s3.S3ObjectStorage;
import net.simonovski.storage.spring.StorageAutoConfiguration;
import net.simonovski.storage.spring.StorageProperties;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Conditional;

/**
 * Registers an {@link S3ObjectStorage} when the access key and secret key are both set. Ordered
 * {@code before} {@link StorageAutoConfiguration}, whose {@code ObjectStorage} bean is
 * {@code @ConditionalOnMissingBean}, so S3 wins deterministically.
 */
@AutoConfiguration(before = StorageAutoConfiguration.class)
@EnableConfigurationProperties(StorageProperties.class)
public class S3StorageAutoConfiguration {

  /**
   * {@code destroyMethod = "close"} releases the SDK's connection pool and the presigner with the
   * context.
   */
  @Bean(destroyMethod = "close")
  @Conditional(S3ConfiguredCondition.class)
  @ConditionalOnMissingBean(ObjectStorage.class)
  public ObjectStorage objectStorage(final StorageProperties properties) {
    return S3ObjectStorage.fromProperties(properties);
  }
}
