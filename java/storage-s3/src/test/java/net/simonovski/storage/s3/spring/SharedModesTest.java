package net.simonovski.storage.s3.spring;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.assertj.core.api.Assertions.catchThrowable;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.io.IOException;
import java.io.InputStream;
import java.time.Duration;
import java.util.Locale;
import java.util.stream.Stream;
import java.util.stream.StreamSupport;
import net.simonovski.storage.ObjectKey;
import net.simonovski.storage.ObjectStorage;
import net.simonovski.storage.StorageUnavailableException;
import net.simonovski.storage.UnavailableObjectStorage;
import net.simonovski.storage.s3.S3ObjectStorage;
import net.simonovski.storage.spring.StorageMode;
import net.simonovski.storage.spring.StorageProperties;
import org.junit.jupiter.api.DynamicTest;
import org.junit.jupiter.api.TestFactory;

/** The mode decision matrix of testdata/modes.json, for the cases the S3 module decides. */
class SharedModesTest {

  @TestFactory
  Stream<DynamicTest> everyS3CaseBehavesAsStated() throws IOException {
    return StreamSupport.stream(fixture().spliterator(), false)
        .filter(node -> node.get("withS3").asBoolean())
        .map(
            node ->
                DynamicTest.dynamicTest(
                    node.get("name").asText(),
                    () -> {
                      final StorageProperties properties = properties(node);
                      final String expect = node.get("expect").asText();
                      String message = "";
                      switch (expect) {
                        case "s3" -> {
                          final ObjectStorage built = S3ObjectStorage.fromProperties(properties);
                          assertThat(built).isInstanceOf(S3ObjectStorage.class);
                          ((S3ObjectStorage) built).close();
                        }
                        case "startup-failure" ->
                            message =
                                assertThatThrownBy(() -> S3ObjectStorage.fromProperties(properties))
                                    .isInstanceOf(StorageUnavailableException.class)
                                    .actual()
                                    .getMessage();
                        case "unavailable" -> {
                          final ObjectStorage built = S3ObjectStorage.fromProperties(properties);
                          assertThat(built).isInstanceOf(UnavailableObjectStorage.class);
                          message =
                              catchThrowable(() -> built.exists(ObjectKey.of("k"))).getMessage();
                        }
                        default ->
                            message =
                                assertThatThrownBy(() -> S3ObjectStorage.fromProperties(properties))
                                    .isInstanceOf(IllegalArgumentException.class)
                                    .actual()
                                    .getMessage();
                      }
                      if (!expect.equals("s3")) {
                        final JsonNode want =
                            node.has("messageJava") ? node.get("messageJava") : node.get("message");
                        assertThat(message).isEqualTo(want.asText());
                      }
                    }));
  }

  private static JsonNode fixture() throws IOException {
    try (InputStream in =
        SharedModesTest.class.getClassLoader().getResourceAsStream("modes.json")) {
      return new ObjectMapper().readTree(in);
    }
  }

  private static StorageProperties properties(final JsonNode node) {
    final StorageProperties properties = new StorageProperties();
    if (!node.get("mode").asText().isEmpty()) {
      properties.setMode(StorageMode.valueOf(node.get("mode").asText().toUpperCase(Locale.ROOT)));
    }
    final StorageProperties.S3 s3 = properties.getS3();
    s3.setAccessKey(node.get("accessKey").asText());
    s3.setSecretKey(node.get("secretKey").asText());
    final JsonNode given = node.path("s3");
    s3.setEndpoint(given.path("endpoint").asText(""));
    s3.setRegion(given.path("region").asText(""));
    s3.setBucket(given.path("bucket").asText(""));
    if (given.has("presignTtlSeconds")) {
      s3.setPresignTtl(Duration.ofSeconds(given.get("presignTtlSeconds").asLong()));
    }
    return properties;
  }
}
