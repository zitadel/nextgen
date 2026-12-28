package com.zitadel.auth.metadata;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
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
    @Test
    void metadataVectors() {
        for (var one : com.zitadel.auth.Vectors.cases("metadata", "cases")) {
            Map<String, Object> c = one.map();
            String issuer = Vectors.text(c.get("issuer"));
            if (c.get("error") == null) {
                assertDoesNotThrow(() -> ZitadelServerMetadata.parse(c.get("document"), issuer),
                        Vectors.text(c.get("name")));
            } else {
                var thrown = assertThrows(ZitadelAuthException.class,
                        () -> ZitadelServerMetadata.parse(c.get("document"), issuer), Vectors.text(c.get("name")));
                assertEquals(c.get("error"), thrown.code().wire(), Vectors.text(c.get("name")));
            }
            one.passed();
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
