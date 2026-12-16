package net.simonovski.storage.spring;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.fasterxml.jackson.databind.JsonNode;
import java.util.Locale;
import java.util.stream.Stream;
import java.util.stream.StreamSupport;
import net.simonovski.storage.ObjectKey;
import net.simonovski.storage.ObjectStorage;
import net.simonovski.storage.SharedFixtures;
import net.simonovski.storage.StorageUnavailableException;
import net.simonovski.storage.UnavailableObjectStorage;
import org.junit.jupiter.api.DynamicTest;
import org.junit.jupiter.api.TestFactory;

/** The mode decision matrix of testdata/modes.json, for the cases only the core module decides. */
class SharedModesTest {

  static StorageProperties properties(final JsonNode node) {
    final StorageProperties properties = new StorageProperties();
    if (!node.get("mode").asText().isEmpty()) {
      properties.setMode(StorageMode.valueOf(node.get("mode").asText().toUpperCase(Locale.ROOT)));
    }
    properties.getS3().setAccessKey(node.get("accessKey").asText());
    properties.getS3().setSecretKey(node.get("secretKey").asText());
    return properties;
  }

  @TestFactory
  Stream<DynamicTest> everyCoreCaseBehavesAsStated() {
    return StreamSupport.stream(SharedFixtures.json("modes.json").spliterator(), false)
        .filter(node -> !node.get("withS3").asBoolean())
        .map(
            node ->
                DynamicTest.dynamicTest(
                    node.get("name").asText(),
                    () -> {
                      final StorageProperties properties = properties(node);
                      final String message;
                      if (node.get("expect").asText().equals("startup-failure")) {
                        final StorageUnavailableException failure =
                            org.assertj.core.api.Assertions.catchThrowableOfType(
                                StorageUnavailableException.class,
                                () -> FallbackStorage.of(properties));
                        assertThat(failure).isNotNull();
                        message = failure.getMessage();
                      } else {
                        final ObjectStorage built = FallbackStorage.of(properties);
                        assertThat(built).isInstanceOf(UnavailableObjectStorage.class);
                        message =
                            assertThatThrownBy(() -> built.exists(ObjectKey.of("k")))
                                .isInstanceOf(StorageUnavailableException.class)
                                .actual()
                                .getMessage();
                      }
                      assertThat(message).isEqualTo(SharedFixtures.javaMessage(node));
                    }));
  }
}
