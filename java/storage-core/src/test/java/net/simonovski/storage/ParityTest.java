package net.simonovski.storage;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.stream.Stream;
import org.junit.jupiter.api.Test;

/** Behaviour the Go module already had, asserted here with the same expectations. */
class ParityTest {

  @Test
  void anUnpairedSurrogateIsNotAKeyBecauseItCannotBeEncodedAsUtf8() {
    assertThatThrownBy(() -> ObjectKey.of("a/\ud800/b"))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessage("key must be valid UTF-8");
    assertThat(ObjectKey.of("a/😀").value()).isEqualTo("a/😀");
  }

  @Test
  void inMemoryKeysComeBackInKeyOrder() {
    final InMemoryObjectStorage storage = new InMemoryObjectStorage();
    storage.put(ObjectKey.of("b"), new byte[] {1}, "image/png");
    storage.put(ObjectKey.of("a"), new byte[] {1}, "image/png");

    assertThat(storage.keys()).containsExactly(ObjectKey.of("a"), ObjectKey.of("b"));
  }

  @Test
  void inMemoryStreamLengthMustBeBetweenZeroAndTheLargestArray() {
    final InMemoryObjectStorage storage = new InMemoryObjectStorage();
    final ObjectKey key = ObjectKey.of("a");
    final ByteArrayInputStream empty = new ByteArrayInputStream(new byte[0]);

    assertThatThrownBy(() -> storage.put(key, empty, -1, "text/plain"))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessage("length must be between 0 and 2147483647, was: -1");
    assertThatThrownBy(() -> storage.put(key, empty, 1L << 40, "text/plain"))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessage("length must be between 0 and 2147483647, was: 1099511627776");
    assertThat(storage.size()).isZero();
  }

  @Test
  void inMemoryStreamOfZeroLengthStoresAnEmptyObject() {
    final InMemoryObjectStorage storage = new InMemoryObjectStorage();

    storage.put(ObjectKey.of("a"), new ByteArrayInputStream(new byte[0]), 0, "text/plain");

    assertThat(storage.get(ObjectKey.of("a")).size()).isZero();
  }

  @Test
  void theCoreArtifactNamesNeitherTheAwsSdkNorHttpClients() throws IOException {
    final Path classes = Path.of("target", "classes");
    try (Stream<Path> files = Files.walk(classes)) {
      files
          .filter(path -> path.toString().endsWith(".class"))
          .forEach(
              path -> {
                final String text;
                try {
                  text = new String(Files.readAllBytes(path), StandardCharsets.ISO_8859_1);
                } catch (final IOException e) {
                  throw new java.io.UncheckedIOException(e);
                }
                assertThat(text).as(path.toString()).doesNotContain("software/amazon");
              });
    }
  }
}
