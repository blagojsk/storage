package net.simonovski.storage;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.io.IOException;
import java.io.InputStream;
import java.io.UncheckedIOException;

/** Reads the fixtures in the repository's root testdata/, which the Go suites read too. */
public final class SharedFixtures {

  private static final ObjectMapper JSON = new ObjectMapper();

  private SharedFixtures() {}

  public static byte[] bytes(final String name) {
    try (InputStream in = SharedFixtures.class.getClassLoader().getResourceAsStream(name)) {
      if (in == null) {
        throw new IllegalStateException("test fixture " + name + " is missing");
      }
      return in.readAllBytes();
    } catch (final IOException e) {
      throw new UncheckedIOException(e);
    }
  }

  public static JsonNode json(final String name) {
    try {
      return JSON.readTree(bytes(name));
    } catch (final IOException e) {
      throw new UncheckedIOException(e);
    }
  }

  public static String javaMessage(final JsonNode node) {
    return (node.has("messageJava") ? node.get("messageJava") : node.get("message")).asText();
  }
}
