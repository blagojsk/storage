package net.simonovski.storage.s3;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatCode;
import static org.assertj.core.api.Assertions.assertThatExceptionOfType;

import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.ServiceLoader;
import org.junit.jupiter.api.Test;
import software.amazon.awssdk.http.SdkHttpService;
import software.amazon.awssdk.http.async.SdkAsyncHttpService;

/**
 * Pins the pom's HTTP client exclusions on this module's own classpath: the SDK fails at startup if
 * two sync clients are reachable, and a renamed artifact would sail past an exclusion.
 */
class S3HttpClientClasspathTest {

  @Test
  void apacheClientIsExcluded() {
    assertThatExceptionOfType(ClassNotFoundException.class)
        .isThrownBy(() -> Class.forName("software.amazon.awssdk.http.apache.ApacheHttpClient"));
  }

  @Test
  void apache5ClientIsExcluded() {
    assertThatExceptionOfType(ClassNotFoundException.class)
        .isThrownBy(() -> Class.forName("software.amazon.awssdk.http.apache5.Apache5HttpClient"));
  }

  @Test
  void urlConnectionClientIsThePresentSyncClient() {
    assertThatCode(
            () ->
                Class.forName("software.amazon.awssdk.http.urlconnection.UrlConnectionHttpClient"))
        .doesNotThrowAnyException();
  }

  @Test
  void nettyIsExcluded() {
    assertThatExceptionOfType(ClassNotFoundException.class)
        .isThrownBy(
            () -> Class.forName("software.amazon.awssdk.http.nio.netty.NettyNioAsyncHttpClient"));
  }

  @Test
  void exactlyOneSyncHttpClientIsRegisteredWithTheSdk() {
    final List<String> clients = new ArrayList<>();
    ServiceLoader.load(SdkHttpService.class)
        .forEach(service -> clients.add(service.getClass().getName()));

    assertThat(clients)
        .containsExactly("software.amazon.awssdk.http.urlconnection.UrlConnectionSdkHttpService");
    assertThat(ServiceLoader.load(SdkAsyncHttpService.class)).isEmpty();
  }

  @Test
  void theUrlConnectionClientIsACompileDependencyOfThePublishedPom() throws IOException {
    final String pom = Files.readString(Path.of("pom.xml"));
    final int start = pom.indexOf("<artifactId>url-connection-client</artifactId>");
    final String dependency = pom.substring(start, pom.indexOf("</dependency>", start));

    assertThat(start).isPositive();
    assertThat(dependency).doesNotContain("<scope>").doesNotContain("<optional>");
    assertThat(pom)
        .contains("<artifactId>apache-client</artifactId>")
        .contains("<artifactId>apache5-client</artifactId>")
        .contains("<artifactId>netty-nio-client</artifactId>");
  }
}
