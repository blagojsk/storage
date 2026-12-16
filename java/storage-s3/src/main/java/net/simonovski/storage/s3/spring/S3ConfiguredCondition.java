package net.simonovski.storage.s3.spring;

import net.simonovski.storage.spring.StorageProperties;
import org.springframework.boot.context.properties.bind.Binder;
import org.springframework.context.annotation.Condition;
import org.springframework.context.annotation.ConditionContext;
import org.springframework.core.type.AnnotatedTypeMetadata;

/**
 * Whether {@code storage.s3.access-key} and {@code storage.s3.secret-key} are both set to
 * something.
 *
 * <p>Not {@code @ConditionalOnProperty}, which treats a present-and-empty property ({@code
 * access-key: ${STORAGE_S3_ACCESS_KEY:}}) as set. Not a {@code null} return from the bean method
 * either: {@code @ConditionalOnMissingBean} matches on the declared return type, so the core
 * fallback would never register.
 */
public class S3ConfiguredCondition implements Condition {

  @Override
  public boolean matches(final ConditionContext context, final AnnotatedTypeMetadata metadata) {
    return Binder.get(context.getEnvironment())
        .bind("storage", StorageProperties.class)
        .orElseGet(StorageProperties::new)
        .isConfigured();
  }
}
