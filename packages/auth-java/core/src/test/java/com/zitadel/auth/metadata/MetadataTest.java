package com.zitadel.auth.metadata;

import static org.junit.jupiter.api.Assertions.*;
import org.junit.jupiter.api.Test;
import java.util.Map;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelHttp;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.port.ZitadelServices;
import java.util.List;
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
            "/token\",\"jwks_uri\":\"https://zitadel.example.com//oauth/v2/keys\"},\"error\":\"issuer_mismatch\"}" +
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

    private static ZitadelDiscovery discovery(ZitadelHttp http) {
        return new ZitadelDiscovery(ZitadelServices.builder().http(http).build());
    }

    private static final List<String> PATHS = List.of("/.well-known/openid-configuration",
            "/.well-known/oauth-authorization-server");

    @Test
    void discoverCachesAndFallsBack() {
        for (var path : PATHS) {
            var calls = new AtomicInteger();
            var discovery = discovery((request, timeout) -> {
                if (!request.url().getPath().equals(path)) {
                    return ZitadelHttpResponse.of(404);
                }
                calls.incrementAndGet();
                return ZitadelHttpResponse.json(200, "{\"issuer\":\"" + ISSUER + "\",\"token_endpoint\":\"" + ISSUER
                        + "/token\",\"authorization_response_iss_parameter_supported\":true}");
            });
            for (int i = 0; i < 2; i++) {
                var found = discovery.discover(ISSUER);
                assertEquals(ISSUER + "/token", found.tokenEndpoint(), path);
                assertTrue(found.authorizationResponseIssParameterSupported());
            }
            assertEquals(1, calls.get(), path);
        }
    }

    @Test
    void parseRefusals() {
        Map.of("{\"issuer\":\"https://id.example.com/\"}", ZitadelErrorCode.ISSUER_MISMATCH,
                "{\"issuer\":\"https://id.example.com\",\"token_endpoint\":\"http://evil.example\"}",
                ZitadelErrorCode.SERVER_REFUSED).forEach((body, want) -> assertEquals(want,
                        assertThrows(ZitadelAuthException.class,
                                () -> ZitadelServerMetadata.parse(Json.parse(body), ISSUER)).code(), body));
        var discovery = discovery((request, timeout) -> ZitadelHttpResponse.of(200, "nope"));
        assertThrows(ZitadelAuthException.class, () -> discovery.discover(ISSUER));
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
    void aServerThatIsDownIsNotARefusal() {
        for (var down : PATHS) {
            var discovery = discovery((request, timeout) -> ZitadelHttpResponse
                    .of(request.url().getPath().equals(down) ? 503 : 404));
            assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE,
                    assertThrows(ZitadelAuthException.class, () -> discovery.discover(ISSUER)).code(), down);
        }
    }
}
