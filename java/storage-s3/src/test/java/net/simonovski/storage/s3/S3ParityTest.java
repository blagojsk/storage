package net.simonovski.storage.s3;

import static com.github.tomakehurst.wiremock.client.WireMock.aResponse;
import static com.github.tomakehurst.wiremock.client.WireMock.anyRequestedFor;
import static com.github.tomakehurst.wiremock.client.WireMock.anyUrl;
import static com.github.tomakehurst.wiremock.client.WireMock.delete;
import static com.github.tomakehurst.wiremock.client.WireMock.get;
import static com.github.tomakehurst.wiremock.client.WireMock.put;
import static com.github.tomakehurst.wiremock.matching.UrlPattern.ANY;
import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatCode;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import com.github.tomakehurst.wiremock.core.WireMockConfiguration;
import com.github.tomakehurst.wiremock.junit5.WireMockExtension;
import com.github.tomakehurst.wiremock.verification.LoggedRequest;
import java.io.ByteArrayInputStream;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.List;
import net.simonovski.storage.ObjectKey;
import net.simonovski.storage.StorageException;
import net.simonovski.storage.StorageUnavailableException;
import net.simonovski.storage.StoredObject;
import net.simonovski.storage.spring.StorageProperties;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.RegisterExtension;

/** Behaviour the Go adapter already had, asserted here with the same expectations. */
class S3ParityTest {

  private static final ObjectKey KEY = ObjectKey.of("listings/42/photo.jpg");

  @RegisterExtension
  private final WireMockExtension store =
      WireMockExtension.newInstance()
          .options(WireMockConfiguration.options().dynamicPort())
          .build();

  private S3ObjectStorage storage() {
    return new S3ObjectStorage(
        S3Config.of(
                URI.create(store.baseUrl()),
                "eu-central-1",
                "sample-photos",
                "AKIAEXAMPLE",
                "secret")
            .withPathStyle(true));
  }

  @Test
  void theConfigNeverPrintsItsSecretKey() {
    final S3Config config =
        S3Config.of(
            URI.create("https://nbg1.your-objectstorage.com"),
            "nbg1",
            "sample-photos",
            "AKIAEXAMPLE",
            "very-secret");

    assertThat(config.toString()).doesNotContain("very-secret").contains("AKIAEXAMPLE");
  }

  @Test
  void anObjectStoredWithoutAContentTypeIsServedAsOctetStream() {
    store.stubFor(
        get(anyUrl())
            .willReturn(aResponse().withStatus(200).withHeader("Content-Type", "").withBody("x")));

    try (S3ObjectStorage storage = storage()) {
      final StoredObject stored = storage.get(KEY);

      assertThat(stored.contentType()).isEqualTo("application/octet-stream");
    }
  }

  @Test
  void aStreamOfNegativeLengthIsRefusedBeforeReachingTheStore() {
    try (S3ObjectStorage storage = storage()) {
      assertThatThrownBy(
              () -> storage.put(KEY, new ByteArrayInputStream(new byte[0]), -1, "text/plain"))
          .isInstanceOf(IllegalArgumentException.class)
          .hasMessage("length must not be negative, was: -1");
    }
    assertThat(store.findAll(anyRequestedFor(ANY))).isEmpty();
  }

  @Test
  void aNonPositiveTtlIsRefusedWhenPresigning() {
    try (S3ObjectStorage storage = storage()) {
      assertThatThrownBy(() -> storage.presignGet(KEY, Duration.ZERO))
          .isInstanceOf(IllegalArgumentException.class)
          .hasMessage("ttl must be positive, was: PT0S");
      assertThatThrownBy(() -> storage.presignGet(KEY, Duration.ofSeconds(-1)))
          .isInstanceOf(IllegalArgumentException.class)
          .hasMessage("ttl must be positive, was: PT-1S");
    }
  }

  @Test
  void presigningBeyondSevenDaysFailsAsAStorageException() {
    try (S3ObjectStorage storage = storage()) {
      assertThatThrownBy(() -> storage.presignGet(KEY, Duration.ofDays(30)))
          .isExactlyInstanceOf(StorageException.class)
          .hasMessageStartingWith("Could not presign " + KEY + ": ")
          .hasMessageContaining("at most 7 days");
    }
  }

  @Test
  void aKeyWithSpecialCharactersIsEscapedOnceInAPresignedUrl() {
    try (S3ObjectStorage storage = storage()) {
      final URI url =
          storage.presignGet(ObjectKey.of("photos/my file+two.png"), Duration.ofMinutes(1));

      assertThat(url.getRawPath()).isEqualTo("/sample-photos/photos/my%20file%2Btwo.png");
    }
  }

  @Test
  void deletingWithABareFourOhFourSucceedsQuietly() {
    store.stubFor(delete(anyUrl()).willReturn(aResponse().withStatus(404)));

    try (S3ObjectStorage storage = storage()) {
      assertThatCode(() -> storage.delete(KEY)).doesNotThrowAnyException();
    }
  }

  @Test
  void aResponseThatDiesMidBodyIsUnavailable() {
    store.stubFor(
        get(anyUrl())
            .willReturn(
                aResponse()
                    .withStatus(200)
                    .withBody("short")
                    .withFault(
                        com.github.tomakehurst.wiremock.http.Fault.MALFORMED_RESPONSE_CHUNK)));

    try (S3ObjectStorage storage = storage()) {
      assertThatThrownBy(() -> storage.get(KEY)).isInstanceOf(StorageUnavailableException.class);
    }
  }

  @Test
  void aPutIsAnOrdinarySigV4RequestWithNoChunkedBodyOrTrailer() {
    store.stubFor(put(anyUrl()).willReturn(aResponse().withStatus(200)));

    try (S3ObjectStorage storage = storage()) {
      storage.put(KEY, "hello".getBytes(StandardCharsets.UTF_8), "text/plain");
    }

    final List<LoggedRequest> requests = store.findAll(anyRequestedFor(ANY));
    assertThat(requests).hasSize(1);
    final LoggedRequest request = requests.get(0);
    assertThat(request.getHeader("Content-Encoding")).isNull();
    assertThat(request.getHeader("X-Amz-Trailer")).isNull();
    assertThat(request.getHeader("X-Amz-Decoded-Content-Length")).isNull();
    assertThat(request.getHeader("x-amz-content-sha256")).doesNotStartWith("STREAMING-");
    assertThat(request.getHeader("Authorization"))
        .startsWith("AWS4-HMAC-SHA256 Credential=AKIAEXAMPLE/");
  }

  @Test
  void anEndpointRefusalQuotesTheValueAsGoDoes() {
    final StorageProperties properties = new StorageProperties();
    properties.getS3().setAccessKey("AKIAEXAMPLE");
    properties.getS3().setSecretKey("secret");
    properties.getS3().setRegion("nbg1");
    properties.getS3().setBucket("sample-photos");
    properties.getS3().setEndpoint("a\"b\\c\n\r\t\u0001\u007fé");

    assertThatThrownBy(() -> S3ObjectStorage.fromProperties(properties))
        .isInstanceOf(IllegalArgumentException.class)
        .hasMessage(
            "endpoint must be a URL with a scheme and a host, was: \"a\\\"b\\\\c\\n\\r\\t\\x01\\x7fé\"");
  }

  @Test
  void aMissingPresignTtlMeansTheDefault() {
    final StorageProperties properties = new StorageProperties();
    properties.getS3().setAccessKey("AKIAEXAMPLE");
    properties.getS3().setSecretKey("secret");
    properties.getS3().setRegion("nbg1");
    properties.getS3().setBucket("sample-photos");
    properties.getS3().setEndpoint("https://nbg1.your-objectstorage.com");
    properties.getS3().setPresignTtl(null);

    try (S3ObjectStorage built = (S3ObjectStorage) S3ObjectStorage.fromProperties(properties)) {
      assertThat(built.presignGet(KEY).getQuery()).contains("X-Amz-Expires=900");
    }
  }
}
