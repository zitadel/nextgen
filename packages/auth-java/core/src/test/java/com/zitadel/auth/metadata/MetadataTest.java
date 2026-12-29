package com.zitadel.auth.metadata;

import static org.junit.jupiter.api.Assertions.*;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import com.zitadel.auth.internal.Urls;
import java.util.Map;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelHttpClient;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.port.ZitadelServices;
import com.zitadel.auth.port.ZitadelAddOutcome;
import com.zitadel.auth.port.ZitadelCache;
import com.zitadel.auth.port.ZitadelQuota;
import com.zitadel.auth.port.ZitadelMemoryCache;
import java.util.List;
import java.io.IOException;
import java.time.Duration;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.util.concurrent.atomic.AtomicInteger;

class MetadataTest {
    private static final String METADATA_CASES =
            "[{\"name\":\"v4\",\"issuer\":\"https://zitadel.example.com\",\"document\":{\"issuer\":\"https://zita" +
            "del.example.com\",\"authorization_endpoint\":\"https://zitadel.example.com/oauth/v2/authorize\",\"to" +
            "ken_endpoint\":\"https://zitadel.example.com/oauth/v2/token\",\"jwks_uri\":\"https://zitadel.example" +
            ".com/oauth/v2/keys\",\"introspection_endpoint\":\"https://zitadel.example.com/oauth/v2/introspect\"," +
            "\"end_session_endpoint\":\"https://zitadel.example.com/oidc/v1/end_session\"},\"error\":null},{\"nam" +
            "e\":\"v5\",\"issuer\":\"https://zitadel.example.com/project\",\"document\":{\"issuer\":\"https://zit" +
            "adel.example.com/project\",\"authorization_endpoint\":\"https://zitadel.example.com/project/oauth/v2" +
            "/authorize\",\"token_endpoint\":\"https://zitadel.example.com/project/oauth/v2/token\",\"jwks_uri\":" +
            "\"https://zitadel.example.com/project/oauth/v2/keys\",\"authorization_response_iss_parameter_support" +
            "ed\":true,\"client_id_metadata_document_supported\":true,\"code_challenge_methods_supported\":[\"S25" +
            "6\"]},\"error\":null},{\"name\":\"loopback\",\"issuer\":\"http://localhost:8080\",\"document\":{\"is" +
            "suer\":\"http://localhost:8080\",\"authorization_endpoint\":\"http://localhost:8080/oauth/v2/authori" +
            "ze\",\"token_endpoint\":\"http://localhost:8080/oauth/v2/token\",\"jwks_uri\":\"http://localhost:808" +
            "0/oauth/v2/keys\"},\"error\":null},{\"name\":\"other issuer\",\"issuer\":\"https://zitadel.example.c" +
            "om\",\"document\":{\"issuer\":\"https://zitadel.example.com/\",\"authorization_endpoint\":\"https://" +
            "zitadel.example.com//oauth/v2/authorize\",\"token_endpoint\":\"https://zitadel.example.com//oauth/v2" +
            "/token\",\"jwks_uri\":\"https://zitadel.example.com//oauth/v2/keys\"},\"error\":\"config_invalid\"}" +
            ",{\"name\":\"plain endpoint\",\"issuer\":\"https://zitadel.example.com\",\"document\":{\"issuer\":\"" +
            "https://zitadel.example.com\",\"authorization_endpoint\":\"https://zitadel.example.com/oauth/v2/auth" +
            "orize\",\"token_endpoint\":\"http://zitadel.example.com/token\",\"jwks_uri\":\"https://zitadel.examp" +
            "le.com/oauth/v2/keys\"},\"error\":\"server_refused\"},{\"name\":\"not an object\",\"issuer\":\"https" +
            "://zitadel.example.com\",\"document\":[1],\"error\":\"server_refused\"}]";

    @Test
    void metadataVectors() {
        for (var one : Json.list(Json.parse(METADATA_CASES))) {
            Map<String, Object> c = Json.map(one);
            String issuer = Json.text(c.get("issuer"));
            if (c.get("error") == null) {
                assertDoesNotThrow(() -> ZitadelServerMetadata.parse(c.get("document"), issuer),
                        Json.text(c.get("name")));
            } else {
                var thrown = assertThrows(ZitadelAuthException.class,
                        () -> ZitadelServerMetadata.parse(c.get("document"), issuer), Json.text(c.get("name")));
                assertEquals(c.get("error"), thrown.code().wire(), Json.text(c.get("name")));
            }
        }
    }

    private static final String ISSUER = "https://id.example.com";

    private static ZitadelDiscovery discovery(ZitadelHttpClient http) {
        return new ZitadelDiscovery(ZitadelServices.builder().http(http).build());
    }

    private static final List<String> PATHS = List.of("/.well-known/openid-configuration",
            "/.well-known/oauth-authorization-server");

    @Test
    void readsTheDocumentOnce() {
        var calls = new AtomicInteger();
        var discovery = discovery((request, timeout) -> {
            if (!request.url().getPath().equals(PATHS.get(0))) {
                return ZitadelHttpResponse.of(404);
            }
            calls.incrementAndGet();
            return ZitadelHttpResponse.json(200, "{\"issuer\":\"" + ISSUER + "\",\"token_endpoint\":\"" + ISSUER
                    + "/token\",\"authorization_response_iss_parameter_supported\":true}");
        });
        for (int i = 0; i < 2; i++) {
            var found = discovery.discover(ISSUER);
            assertEquals(ISSUER, found.issuer());
        }
        assertEquals(1, calls.get());
    }

    @Test
    void fallsBackToTheRFC8414Address() {
        var discovery = discovery((request, timeout) -> {
            if (!request.url().getPath().equals(PATHS.get(1))) {
                return ZitadelHttpResponse.of(404);
            }
            return ZitadelHttpResponse.json(200, "{\"issuer\":\"" + ISSUER + "\",\"token_endpoint\":\"" + ISSUER
                    + "/token\"}");
        });
        assertEquals(ISSUER + "/token", discovery.discover(ISSUER).tokenEndpoint());
    }

    @Test
    void refusesAnotherIssuerAndAMissingTokenAddress() {
        assertEquals(ZitadelErrorCode.ISSUER_MISMATCH, assertThrows(ZitadelAuthException.class,
                () -> ZitadelServerMetadata.parse(Json.parse("{\"issuer\":\"https://other.example.com\"}"), ISSUER))
                .code());
        assertEquals(ZitadelErrorCode.SERVER_REFUSED, assertThrows(ZitadelAuthException.class,
                () -> ZitadelServerMetadata.parse(Json.parse("{\"issuer\":\"" + ISSUER + "\"}"), ISSUER)).code());
    }

    @Test
    void refusesTheDocument() {
        Map.of("{\"issuer\":\"" + ISSUER + "\",\"token_endpoint\":\"http://evil.example\"}",
                ZitadelErrorCode.SERVER_REFUSED).forEach((body, want) -> assertEquals(want,
                        assertThrows(ZitadelAuthException.class,
                                () -> ZitadelServerMetadata.parse(Json.parse(body), ISSUER)).code(), body));
        assertEquals(ZitadelErrorCode.SERVER_REFUSED, assertThrows(ZitadelAuthException.class,
                () -> ZitadelServerMetadata.parse("nope", ISSUER)).code());
    }

    @Test
    void reportsATrailingSlashInTheConfiguredIssuerAsAConfigurationError() {
        assertEquals("issuer", assertThrows(ZitadelAuthException.class,
                () -> ZitadelServerMetadata.parse(Json.parse("{\"issuer\":\"" + ISSUER + "\"}"), ISSUER + "/"))
                .field());
    }

    @Test
    void refusesADocumentWhoseIssuerHasASlashAsConfigurationError() {
        var error = assertThrows(ZitadelAuthException.class, () -> ZitadelServerMetadata.parse(
                Json.parse("{\"issuer\":\"" + ISSUER + "/\"}"), ISSUER));
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
    }

    @Test
    void allowsHttpOnlyOnLoopback() {
        assertTrue(Urls.isSecure("http://localhost:1"));
        assertFalse(Urls.isSecure("http://a.example"));
    }

    @ParameterizedTest
    @CsvSource({"localhost,true", "127.0.0.1,true", "[::1],true", "127.0.0.2,false", "app.localhost,false"})
    void takesHttpOn(String host, boolean accepted) {
        assertEquals(accepted, Urls.isSecure("http://" + host + "/"));
    }

    @Test
    void mapsTheStatus() {
        Map.of(500, ZitadelErrorCode.SERVER_UNAVAILABLE, 404, ZitadelErrorCode.SERVER_REFUSED)
                .forEach((status, want) -> {
                    var discovery = discovery((request, timeout) -> ZitadelHttpResponse.of(status));
                    assertEquals(want, assertThrows(ZitadelAuthException.class,
                            () -> discovery.discover(ISSUER)).code(), String.valueOf(status));
                });
    }

    @Test
    void documentRoundTrip() {
        var found = ZitadelServerMetadata.parse(Json.parse("{\"issuer\":\"https://id.example.com\","
                + "\"token_endpoint\":\"https://id.example.com/token\",\"jwks_uri\":\"https://id.example.com/keys\","
                + "\"dpop_signing_alg_values_supported\":[\"ES256\"]}"), ISSUER);
        assertEquals(ISSUER, found.issuer());
        assertEquals(ISSUER + "/token", found.tokenEndpoint());
        assertEquals(ISSUER + "/keys", found.keysUrl());
        assertEquals(List.of("ES256"), found.dpopSigningAlgValuesSupported());
    }

    @Test
    void reportsAnOutageAlthoughTheSecondAddressIsUnknown() {
        for (var down : PATHS) {
            var discovery = discovery((request, timeout) -> ZitadelHttpResponse
                    .of(request.url().getPath().equals(down) ? 503 : 404));
            assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE,
                    assertThrows(ZitadelAuthException.class, () -> discovery.discover(ISSUER)).code(), down);
        }
    }

    private static final class Server {
        private final ZitadelFixedClock clock = new ZitadelFixedClock(1000);
        private final AtomicInteger requests = new AtomicInteger();
        private volatile ZitadelHttpClient answer = Server::good;
        private final ZitadelDiscovery discovery = new ZitadelDiscovery(ZitadelServices.builder()
                .clock(clock)
                .http((request, timeout) -> {
                    requests.incrementAndGet();
                    return answer.send(request, timeout);
                })
                .build());

        private static ZitadelHttpResponse good(ZitadelHttpRequest request, Duration timeout) {
            return ZitadelHttpResponse.json(200,
                    "{\"issuer\":\"" + ISSUER + "\",\"token_endpoint\":\"" + ISSUER + "/token\"}");
        }
    }

    private static Server expired() {
        var server = new Server();
        server.discovery.discover(ISSUER);
        server.clock.advance(Duration.ofSeconds(3601));
        return server;
    }

    private static ZitadelErrorCode code(Server server) {
        return assertThrows(ZitadelAuthException.class, () -> server.discovery.discover(ISSUER)).code();
    }

    @Test
    void isUsedOnAndTheServerIsAskedAgainAfter30Seconds() {
        List<ZitadelHttpClient> failures = List.of((request, timeout) -> ZitadelHttpResponse.of(503),
                (request, timeout) -> ZitadelHttpResponse.of(429),
                (request, timeout) -> {
                    throw new IOException("offline");
                });
        for (var failure : failures) {
            var server = expired();
            server.answer = failure;
            assertEquals(ISSUER, server.discovery.discover(ISSUER).issuer());
            int asked = server.requests.get();
            server.clock.advance(Duration.ofSeconds(29));
            assertEquals(ISSUER, server.discovery.discover(ISSUER).issuer());
            assertEquals(asked, server.requests.get());
            server.clock.advance(Duration.ofSeconds(1));
            server.answer = Server::good;
            server.discovery.discover(ISSUER);
            assertEquals(asked + 1, server.requests.get());
        }
    }

    @Test
    void isNotWaitedForWhileAnotherCallerRefreshes() throws Exception {
        var server = expired();
        var entered = new CountDownLatch(1);
        var release = new CountDownLatch(1);
        server.answer = (request, timeout) -> {
            entered.countDown();
            try {
                release.await(5, TimeUnit.SECONDS);
            } catch (InterruptedException e) {
                throw new IOException(e);
            }
            return Server.good(request, timeout);
        };
        var first = CompletableFuture.supplyAsync(() -> server.discovery.discover(ISSUER));
        assertTrue(entered.await(5, TimeUnit.SECONDS));
        assertEquals(ISSUER, server.discovery.discover(ISSUER).issuer());
        release.countDown();
        first.get(5, TimeUnit.SECONDS);
        assertEquals(2, server.requests.get());
    }

    @Test
    void isDroppedOn() {
        var invalid = Map.of(
                ZitadelHttpResponse.of(200, "{\"issuer\":\"x\"}"), ZitadelErrorCode.ISSUER_MISMATCH,
                ZitadelHttpResponse.of(200, "{\"issuer\":\"" + ISSUER + "\"}"), ZitadelErrorCode.SERVER_REFUSED,
                ZitadelHttpResponse.of(200, "<html>"), ZitadelErrorCode.SERVER_UNAVAILABLE,
                ZitadelHttpResponse.of(404), ZitadelErrorCode.SERVER_REFUSED);
        invalid.forEach((answer, want) -> {
            var server = expired();
            server.answer = (request, timeout) -> answer;
            assertEquals(want, code(server));
            server.answer = (request, timeout) -> ZitadelHttpResponse.of(503);
            assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, code(server));
        });
    }

    @Test
    void isNotUsedAfter24Hours() {
        var late = expired();
        late.clock.advance(Duration.ofSeconds(86_400 - 3601));
        late.answer = (request, timeout) -> ZitadelHttpResponse.of(503);
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, code(late));
    }

    @Test
    void isAbsentAtTheFirstLoadSoTheFailureIsAnError() {
        var server = new Server();
        server.answer = (request, timeout) -> ZitadelHttpResponse.of(503);
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, code(server));
    }

    private static final class FailingCache implements ZitadelCache {
        @Override
        public String get(String key) {
            throw new IllegalStateException("down");
        }

        @Override
        public void put(String key, String value, long lifeSeconds) {
            throw new IllegalStateException("down");
        }

        @Override
        public boolean addIfAbsent(String key, long lifeSeconds) {
            throw new IllegalStateException("down");
        }

        @Override
        public ZitadelAddOutcome addWithinLimit(String key, long lifeSeconds, ZitadelQuota quota) {
            throw new IllegalStateException("down");
        }
    }

    @Test
    void countsAsEmptyAndTakesNothing() {
        var requests = new AtomicInteger();
        var discovery = new ZitadelDiscovery(ZitadelServices.builder()
                .cache(new FailingCache())
                .http((request, timeout) -> {
                    requests.incrementAndGet();
                    return Server.good(request, timeout);
                })
                .build());
        discovery.discover(ISSUER);
        assertEquals(ISSUER, discovery.discover(ISSUER).issuer());
        assertEquals(2, requests.get());
    }

    @Test
    void isReadAgainFromTheServer() {
        for (var entry : List.of("not JSON", "{\"until\":9999999999,\"document\":{\"issuer\":\"x\"}}")) {
            var requests = new AtomicInteger();
            var services = ZitadelServices.builder()
                    .http((request, timeout) -> {
                        requests.incrementAndGet();
                        return Server.good(request, timeout);
                    })
                    .build();
            services.cache().put("zitadel:metadata:" + ISSUER, entry, 60);
            assertEquals(ISSUER, new ZitadelDiscovery(services).discover(ISSUER).issuer());
            assertEquals(1, requests.get());
        }
    }

    @Test
    void dropsAddressesThatAreNotSecure() {
        var found = ZitadelServerMetadata.parse(Json.parse("{\"issuer\":\"" + ISSUER + "\",\"token_endpoint\":\""
                + ISSUER + "/token\",\"jwks_uri\":\"http://evil.example/keys\"}"), ISSUER);
        assertEquals(ISSUER + "/token", found.tokenEndpoint());
        assertNull(found.keysUrl());
    }

    @Test
    void readsItsCachedDocumentAsTheOneOfTheServer() {
        var document = Json.parse("{\"issuer\":\"" + ISSUER + "\",\"token_endpoint\":\"" + ISSUER
                + "/token\",\"jwks_uri\":\"" + ISSUER + "/keys\"}");
        var clock = new ZitadelFixedClock(1000);
        var cache = new ZitadelMemoryCache(10, clock);
        var discovery = new ZitadelDiscovery(ZitadelServices.builder()
                .http((request, timeout) -> ZitadelHttpResponse.json(200, Json.write(document)))
                .cache(cache).clock(clock).build());
        var read = discovery.discover(ISSUER);
        var entry = Json.object(cache.get("zitadel:metadata:" + ISSUER));
        assertEquals(document, entry.get("document"));
        assertEquals(read, ZitadelServerMetadata.parse(entry.get("document"), ISSUER));
    }

    @Test
    void mapsANetworkFailure() {
        var discovery = discovery((request, timeout) -> {
            throw new IOException("offline");
        });
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE,
                assertThrows(ZitadelAuthException.class, () -> discovery.discover(ISSUER)).code());
    }
}
