package net.simonovski.storage.upload;

import static org.assertj.core.api.Assertions.assertThat;

import com.fasterxml.jackson.databind.JsonNode;
import java.util.EnumSet;
import java.util.Set;
import java.util.stream.Stream;
import net.simonovski.storage.SharedFixtures;
import org.junit.jupiter.api.DynamicTest;
import org.junit.jupiter.api.TestFactory;

/** Upload inspection as stated in testdata/uploads.json, which the Go suite asserts too. */
class SharedUploadsTest {

  @TestFactory
  Stream<DynamicTest> everyCaseBehavesAsStated() {
    return java.util.stream.StreamSupport.stream(
            SharedFixtures.json("uploads.json").spliterator(), false)
        .map(
            node ->
                DynamicTest.dynamicTest(
                    node.get("name").asText(),
                    () -> {
                      final UploadInspector inspector = new UploadInspector(rule(node.get("rule")));
                      final JsonNode expect = node.get("expect");
                      if (expect.has("accepted")) {
                        final JsonNode want = expect.get("accepted");
                        final InspectedUpload upload = inspector.inspect(data(node));
                        assertThat(upload.format().name()).isEqualTo(want.get("format").asText());
                        assertThat(upload.contentType())
                            .isEqualTo(want.get("contentType").asText());
                        assertThat(upload.size()).isEqualTo(want.get("size").asInt());
                        assertThat(upload.width()).isEqualTo(want.get("width").asInt());
                        assertThat(upload.height()).isEqualTo(want.get("height").asInt());
                        return;
                      }
                      final JsonNode want = expect.get("rejected");
                      final UploadRejectedException rejected =
                          org.assertj.core.api.Assertions.catchThrowableOfType(
                              UploadRejectedException.class, () -> inspector.inspect(data(node)));
                      assertThat(rejected).isNotNull();
                      assertThat(rejected.reason().name()).isEqualTo(want.get("reason").asText());
                      assertThat(rejected.format().name()).isEqualTo(want.get("format").asText());
                      assertThat(rejected.getMessage()).isEqualTo(want.get("message").asText());
                    }));
  }

  private static byte[] data(final JsonNode node) {
    if (node.has("file")) {
      return SharedFixtures.bytes(node.get("file").asText());
    }
    final String hex = node.get("hex").asText();
    final byte[] bytes = new byte[Math.max(hex.length() / 2, node.path("padTo").asInt(0))];
    for (int i = 0; i < hex.length(); i += 2) {
      bytes[i / 2] = (byte) Integer.parseInt(hex.substring(i, i + 2), 16);
    }
    return bytes;
  }

  private static UploadRule rule(final JsonNode node) {
    final Set<UploadFormat> allowed = EnumSet.noneOf(UploadFormat.class);
    node.get("allowed").forEach(name -> allowed.add(UploadFormat.valueOf(name.asText())));
    return new UploadRule(
        allowed,
        node.get("maxBytes").asLong(),
        node.get("minLongEdge").asInt(),
        node.has("maxDecodedPixels")
            ? node.get("maxDecodedPixels").asLong()
            : UploadRule.DEFAULT_MAX_DECODED_PIXELS);
  }
}
