package net.simonovski.storage;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.fasterxml.jackson.databind.JsonNode;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import org.junit.jupiter.api.Test;

/** The key rule as stated in testdata/object-keys.json, which the Go suite asserts too. */
class SharedObjectKeysTest {

  private static final JsonNode FIXTURE = SharedFixtures.json("object-keys.json");

  private static String value(final JsonNode node) {
    if (node.isTextual()) {
      return node.asText();
    }
    return node.has("key")
        ? node.get("key").asText()
        : node.get("repeat").asText().repeat(node.get("times").asInt());
  }

  @Test
  void everyValidKeyIsAccepted() {
    FIXTURE
        .get("valid")
        .forEach(node -> assertThat(new ObjectKey(value(node)).value()).isEqualTo(value(node)));
  }

  @Test
  void everyInvalidKeyIsRefusedWithTheSharedMessage() {
    FIXTURE
        .get("invalid")
        .forEach(
            node ->
                assertThatThrownBy(() -> new ObjectKey(value(node)))
                    .isInstanceOf(IllegalArgumentException.class)
                    .hasMessage(node.get("message").asText()));
  }

  @Test
  void joinBuildsOrRefusesAsStated() {
    FIXTURE
        .get("join")
        .forEach(
            node -> {
              final List<String> segments = new ArrayList<>();
              node.get("segments").forEach(segment -> segments.add(segment.asText()));
              if (node.has("message")) {
                assertThatThrownBy(() -> ObjectKey.join(segments.toArray(String[]::new)))
                    .isInstanceOf(IllegalArgumentException.class)
                    .hasMessage(node.get("message").asText());
              } else {
                assertThat(ObjectKey.join(segments.toArray(String[]::new)).value())
                    .isEqualTo(node.get("key").asText());
              }
            });
  }

  @Test
  void prefixIsEverythingBeforeTheLastSlash() {
    FIXTURE
        .get("prefix")
        .forEach(
            node ->
                assertThat(ObjectKey.of(node.get("key").asText()).prefix())
                    .isEqualTo(node.get("prefix").asText()));
  }

  @Test
  void keysOrderByUtf16CodeUnit() {
    final List<ObjectKey> expected = new ArrayList<>();
    FIXTURE.get("ordering").forEach(node -> expected.add(ObjectKey.of(node.asText())));
    for (int i = 1; i < expected.size(); i++) {
      assertThat(expected.get(i - 1)).isLessThan(expected.get(i));
    }
    final List<ObjectKey> sorted = new ArrayList<>(expected);
    Collections.reverse(sorted);
    Collections.sort(sorted);
    assertThat(sorted).isEqualTo(expected);
  }
}
