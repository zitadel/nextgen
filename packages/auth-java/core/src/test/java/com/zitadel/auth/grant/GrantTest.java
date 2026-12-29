package com.zitadel.auth.grant;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.TestKeys;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.credential.ZitadelPublicCredential;
import com.zitadel.auth.credential.ZitadelRefreshToken;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.credential.ZitadelSignedCredential;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelClientId;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.jose.ZitadelJwt;
import com.zitadel.auth.metadata.ZitadelServerMetadata;
import com.zitadel.auth.port.ZitadelHttpClient;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.port.ZitadelMemoryCache;
import com.zitadel.auth.port.ZitadelServices;
import com.zitadel.auth.proof.ZitadelDPoPSender;
import java.net.URLDecoder;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.function.Function;
import java.util.stream.IntStream;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

class GrantTest {
    private static final String REFRESH_CASES =
            "[{\"name\":\"renewed\",\"status\":200,\"body\":{\"access_token\":\"new\",\"token_type\":\"Bearer\"," +
            "\"expires_in\":3600,\"refresh_token\":\"r2\"},\"error\":null},{\"name\":\"invalid grant\",\"status\"" +
            ":400,\"body\":{\"error\":\"invalid_grant\"},\"error\":\"renewal_refused\"},{\"name\":\"invalid reque" +
            "st\",\"status\":400,\"body\":{\"error\":\"invalid_request\"},\"error\":\"renewal_refused\"},{\"name" +
            "\":\"invalid client\",\"status\":401,\"body\":{\"error\":\"invalid_client\"},\"error\":\"server_refu" +
            "sed\"},{\"name\":\"server error\",\"status\":500,\"body\":{},\"error\":\"server_unavailable\"},{\"na" +
            "me\":\"too many requests\",\"status\":429,\"body\":{},\"error\":\"server_unavailable\"}]";

    private static final String ID = "https://id.example.com";

    private static Map<String, String> form(ZitadelHttpRequest request) {
        var out = new LinkedHashMap<String, String>();
        for (var pair : request.text().split("&")) {
            var parts = pair.split("=", 2);
            out.put(URLDecoder.decode(parts[0], StandardCharsets.UTF_8),
                    URLDecoder.decode(parts.length > 1 ? parts[1] : "", StandardCharsets.UTF_8));
        }
        return out;
    }

    private static ZitadelHttpResponse json(int status, String body) {
        return ZitadelHttpResponse.json(status, body);
    }

    private static ZitadelTokenClient client(ZitadelHttpClient http, List<String> algorithms) {
        var metadata = new ZitadelServerMetadata(ID, null, ID + "/token", null, ID + "/introspect", ID + "/revoke", null, null,
                false, false, algorithms);
        return new ZitadelTokenClient(() -> metadata, new ZitadelPublicCredential(ZitadelClientId.of("app")),
                ZitadelServices.builder().http(http).build(), ZitadelClientId.of("app"));
    }

    private static ZitadelTokenRenewer renewer(ZitadelHttpClient http) {
        var client = client(http, null);
        return new ZitadelTokenRenewer(client, new ZitadelSealer(List.of(ZitadelSecret.of("s".repeat(32)))),
                client.services());
    }

    private static ZitadelTokenSet held(String refresh) {
        return new ZitadelTokenSet(ZitadelAccessToken.of("old"), null, ZitadelRefreshToken.of(refresh), null,
                List.of());
    }

    private static ZitadelErrorCode code(org.junit.jupiter.api.function.Executable run) {
        return assertThrows(ZitadelAuthException.class, run).code();
    }

    @Nested
    class Send {
        @Test
        void send() {
            var client = client((request, timeout) -> {
                var form = form(request);
                if (!"app".equals(form.get("client_id")) || !"client_credentials".equals(form.get("grant_type"))
                        || !"a b".equals(form.get("scope"))) {
                    return json(400, "{\"error\":\"invalid_request\"}");
                }
                return json(200, "{\"access_token\":\"at\",\"token_type\":\"bearer\",\"expires_in\":60,\"scope\":\"a b\"}");
            }, null);
            var set = client.request(new ZitadelServiceGrant(List.of(ZitadelScope.of("a"), ZitadelScope.of("b")),
                    List.of()));
            assertEquals("at", set.accessToken().reveal());
            assertNotNull(set.expiresAt());
            assertEquals(2, set.scopes().size());
        }

        @Test
        void sendIgnoresALifetimeThatNoClockHolds() {
            for (var lifetime : List.of("1e300", "-1e300", "1e999")) {
                var body = "{\"access_token\":\"at\",\"token_type\":\"bearer\",\"expires_in\":" + lifetime + "}";
                var set = client((request, timeout) -> json(200, body), null).request(new ZitadelServiceGrant());
                assertNull(set.expiresAt(), lifetime);
            }
        }
    }

    @Test
    void sendRefusals() {
        for (var body : List.of("{\"access_token\":\"at\",\"token_type\":\"DPoP\"}", "{\"token_type\":\"Bearer\"}")) {
            assertEquals(ZitadelErrorCode.TOKEN_INVALID, code(() -> client((request, timeout) -> json(200, body), null)
                    .request(new ZitadelServiceGrant())), body);
        }
    }

    @Test
    void revoke() {
        var client = client((request, timeout) -> request.url().getPath().equals("/revoke")
                && "rt".equals(form(request).get("token")) ? ZitadelHttpResponse.of(200)
                        : json(400, "{\"error\":\"invalid_request\"}"), null);
        new ZitadelRevocation(client).revoke(ZitadelRefreshToken.of("rt"));
    }

    @Test
    void renewOnceForParallelCallers() {
        var calls = new AtomicInteger();
        var renewer = renewer((request, timeout) -> {
            calls.incrementAndGet();
            return json(200, "{\"access_token\":\"new\",\"token_type\":\"Bearer\",\"refresh_token\":\"next\"}");
        });
        IntStream.range(0, 20).parallel()
                .forEach(i -> assertEquals("next", renewer.renew(held("old")).refreshToken().reveal()));
        assertEquals(1, calls.get());
    }

    @Test
    void renewRefused() {
        for (var error : List.of("invalid_grant", "invalid_request")) {
            var renewer = renewer((request, timeout) -> json(400, "{\"error\":\"" + error + "\"}"));
            assertEquals(ZitadelErrorCode.RENEWAL_REFUSED, code(() -> renewer.renew(held("old"))), error);
        }
        var down = renewer((request, timeout) -> ZitadelHttpResponse.of(503));
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, code(() -> down.renew(held("old"))));
    }

    @Test
    void parameters() {
        Params code = new ZitadelCodeGrant("c", "v", "r", List.of()).parameters();
        assertEquals("v", code.get("code_verifier"));
        assertNull(code.get("resource"));
        assertEquals(ZitadelErrorCode.LOGIN_REQUIRED, code(() -> new ZitadelRefreshGrant(null).parameters()));
        var signer = TestKeys.signer();
        var assertion = new ZitadelAssertionGrant(signer, "u", ID, List.of(), null).parameters().get("assertion");
        assertEquals("u", ZitadelJwt.peek(assertion).text("sub"));
        assertEquals(ID, ZitadelJwt.peek(assertion).text("aud"));
        assertEquals(ZitadelErrorCode.CONFIG_INVALID,
                code(() -> new ZitadelAssertionGrant(null, null, null, List.of(), null).parameters()));
    }

    @Test
    void renewTwoAPIsWithOneUseRefreshTokens() {
        var count = new AtomicInteger();
        var renewer = renewer((request, timeout) -> {
            synchronized (count) {
                var form = form(request);
                var valid = "r" + count.get();
                if (!valid.equals(form.get("refresh_token"))) {
                    return json(400, "{\"error\":\"invalid_grant\"}");
                }
                return json(200, Json.write(Map.of("access_token", form.get("resource"), "token_type", "Bearer",
                        "refresh_token", "r" + count.incrementAndGet())));
            }
        });
        IntStream.range(0, 20).parallel().forEach(i -> {
            var resource = i % 2 == 0 ? "https://a" : "https://b";
            assertEquals(resource,
                    renewer.renew(held("r0"), ZitadelResourceUrl.of(resource)).accessToken().reveal());
        });
        assertEquals(2, count.get());
    }

    @Test
    void refreshCases() {
        for (var one : Json.list(Json.parse(REFRESH_CASES))) {
            var c = Json.map(one);
            var renewer = renewer((request, timeout) -> json((int) ((Number) c.get("status")).longValue(),
                    Json.write(c.get("body"))));
            if (c.get("error") == null) {
                assertEquals("new", renewer.renew(held("old")).accessToken().reveal(), Json.text(c.get("name")));
            } else {
                assertEquals(c.get("error"), code(() -> renewer.renew(held("old"))).wire(),
                        Json.text(c.get("name")));
            }
        }
    }

    private static ZitadelTokenClient dpop(List<String> algorithms, ZitadelHttpClient http) {
        return client(http, algorithms).withDpop(new ZitadelDPoPSender(TestKeys.signer()));
    }

    private static String answer(String token, String type) {
        return "{\"access_token\":\"" + token + "\",\"token_type\":\"" + type + "\"}";
    }

    @Test
    void aDPoPTokenRequest() {
        var calls = new AtomicInteger();
        var client = dpop(List.of("ES256"), (request, timeout) -> {
            calls.incrementAndGet();
            var proof = ZitadelJwt.peek(request.header("dpop"));
            if (!"POST".equals(proof.text("htm")) || !proof.text("htu").endsWith("/token") || proof.get("ath") != null) {
                return json(400, "{\"error\":\"invalid_dpop_proof\"}");
            }
            if (!"n-1".equals(proof.text("nonce"))) {
                return json(400, "{\"error\":\"use_dpop_nonce\"}").withHeader("dpop-nonce", "n-1");
            }
            return json(200, answer("at", "DPoP"));
        });
        for (var want : List.of(2, 3)) {
            assertEquals("at", client.request(new ZitadelServiceGrant()).accessToken().reveal());
            assertEquals(want, calls.get());
        }
        client.withCredential(new ZitadelPublicCredential(ZitadelClientId.of("other")))
                .request(new ZitadelServiceGrant());
        assertEquals(4, calls.get());
    }

    @Nested
    class ADPoPIntrospectionAndRevocation {
        private final List<ZitadelHttpRequest> calls = new ArrayList<>();

        private ZitadelTokenClient signed(List<String> algorithms, Function<ZitadelHttpRequest, ZitadelHttpResponse> answer) {
            return dpop(algorithms, (request, timeout) -> {
                calls.add(request);
                return answer.apply(request);
            }).withCredential(new ZitadelSignedCredential(TestKeys.signer()));
        }

        private void call(ZitadelTokenClient client, String path) {
            if (path.equals("introspect")) {
                client.introspect(ZitadelAccessToken.of("at"));
            } else {
                client.revoke(ZitadelAccessToken.of("at"));
            }
        }

        @ParameterizedTest
        @ValueSource(strings = {"introspect", "revoke"})
        void sendsAProof(String path) {
            call(signed(List.of("ES256"), request -> json(200, "{\"active\":true}")), path);
            assertEquals(1, calls.size());
            var proof = ZitadelJwt.peek(calls.get(0).header("dpop"));
            assertEquals("POST", proof.text("htm"));
            assertEquals(ID + "/" + path, proof.text("htu"));
            assertNull(proof.get("ath"));
            assertNull(proof.get("nonce"));
            assertNull(calls.get(0).header("authorization"));
        }

        @ParameterizedTest
        @ValueSource(strings = {"introspect", "revoke"})
        void triesOnceMoreWithTheNonceAndAFreshClientAssertion(String path) {
            var client = signed(List.of("ES256"), request -> "n-1".equals(
                    ZitadelJwt.peek(request.header("dpop")).text("nonce")) ? json(200, "{\"active\":true}")
                            : json(400, "{\"error\":\"use_dpop_nonce\"}").withHeader("dpop-nonce", "n-1"));
            call(client, path);
            assertEquals(2, calls.size());
            assertEquals("n-1", ZitadelJwt.peek(calls.get(1).header("dpop")).text("nonce"));
            assertNotEquals(form(calls.get(0)).get("client_assertion"), form(calls.get(1)).get("client_assertion"));
            call(client, path);
            assertEquals(3, calls.size());
        }

        @ParameterizedTest
        @ValueSource(strings = {"introspect", "revoke"})
        void triesOnlyOnceMore(String path) {
            var client = signed(List.of("ES256"), request -> json(400, "{\"error\":\"use_dpop_nonce\"}")
                    .withHeader("dpop-nonce", UUID.randomUUID().toString()));
            var refused = assertThrows(ZitadelAuthException.class, () -> call(client, path));
            assertEquals("use_dpop_nonce", refused.serverError());
            assertEquals(2, calls.size());
        }

        @ParameterizedTest
        @ValueSource(strings = {"introspect", "revoke"})
        void asksAServerThatListsNoAlgorithm(String path) {
            call(signed(List.of(), request -> json(200, "{\"active\":true}")), path);
            assertEquals(1, calls.size());
            assertNotNull(calls.get(0).header("dpop"));
        }

        @ParameterizedTest
        @ValueSource(strings = {"introspect", "revoke"})
        void sendsNoProofWithoutDPoP(String path) {
            call(client((request, timeout) -> {
                calls.add(request);
                return json(200, "{\"active\":true}");
            }, null), path);
            assertEquals(1, calls.size());
            assertNull(calls.get(0).header("dpop"));
        }
    }

    @Test
    void aDPoPClientNeverTakesABearerToken() {
        var calls = new AtomicInteger();
        ZitadelHttpClient bearer = (request, timeout) -> {
            calls.incrementAndGet();
            return json(200, answer("at", "Bearer"));
        };
        assertEquals(ZitadelErrorCode.PROOF_INVALID,
                code(() -> dpop(List.of("ES256"), bearer).request(new ZitadelServiceGrant())));
        for (var algorithms : java.util.Arrays.asList(null, List.of("EdDSA"))) {
            calls.set(0);
            assertEquals(ZitadelErrorCode.SERVER_REFUSED,
                    code(() -> dpop(algorithms, bearer).request(new ZitadelServiceGrant())));
            assertEquals(0, calls.get());
        }
        calls.set(0);
        var asking = dpop(List.of("ES256"), (request, timeout) -> {
            calls.incrementAndGet();
            return json(400, "{\"error\":\"use_dpop_nonce\"}").withHeader("dpop-nonce", "n");
        });
        assertEquals(ZitadelErrorCode.SERVER_REFUSED, code(() -> asking.request(new ZitadelServiceGrant())));
        assertEquals(2, calls.get());
    }

    private static ZitadelTokenRenewer renewerWithCache(ZitadelHttpClient http, ZitadelMemoryCache cache) {
        var metadata = new ZitadelServerMetadata(ID, null, ID + "/token", null, ID + "/introspect", ID + "/revoke", null,
                null, false, false, null);
        var client = new ZitadelTokenClient(() -> metadata, new ZitadelPublicCredential(ZitadelClientId.of("app")),
                ZitadelServices.builder().http(http).cache(cache).build(), ZitadelClientId.of("app"));
        return new ZitadelTokenRenewer(client, new ZitadelSealer(List.of(ZitadelSecret.of("s".repeat(32)))),
                client.services());
    }

    @Test
    void roundTripTheSealedForm() {
        var set = new ZitadelTokenSet(ZitadelAccessToken.of("at"), java.time.Instant.ofEpochSecond(1_800_000_300L),
                ZitadelRefreshToken.of("refresh-1"), null, List.of(ZitadelScope.of("a")));
        assertEquals(set.toWire(), ZitadelTokenSet.fromWire(set.toWire()).toWire());
    }

    @Test
    void keepsTheConsentLinkAndCauseOfAConsentRequiredAnswer() {
        var client = client((request, timeout) -> json(400,
                "{\"error\":\"consent_required\",\"consent_url\":\"https://login.example/consent\",\"cause\":\"scope\"}"),
                null);
        var error = assertThrows(ZitadelAuthException.class, () -> client.request(new ZitadelServiceGrant()));
        assertEquals(ZitadelErrorCode.SERVER_REFUSED, error.code());
        assertEquals("https://login.example/consent", error.consentUrl());
        assertEquals("scope", error.consentCause());
    }

    @Test
    void introspectsAndRevokesWithTheRightHint() {
        var hints = new ArrayList<String>();
        var client = client((request, timeout) -> {
            if (request.url().getPath().equals("/introspect")) {
                return json(200, "{\"active\":true}");
            }
            hints.add(form(request).get("token_type_hint"));
            return ZitadelHttpResponse.of(200);
        }, null);
        assertEquals(true, client.introspect(ZitadelAccessToken.of("at")).get("active"));
        client.revoke(ZitadelRefreshToken.of("refresh-1"));
        assertEquals(List.of("refresh_token"), hints);
    }

    @Test
    void keepsTheScopesWhenTheAnswerNamesNone() {
        var old = new ZitadelTokenSet(ZitadelAccessToken.of("old"), null, ZitadelRefreshToken.of("old"), null,
                List.of(ZitadelScope.of("openid"), ZitadelScope.of("orders")));
        var renewed = renewer((request, timeout) -> json(200, "{\"access_token\":\"new\",\"token_type\":\"Bearer\"}"))
                .renew(old);
        assertEquals(old.scopes(), renewed.scopes());
    }

    @Test
    void hasTheFormAndTheKeyThatAllLibrariesShare() {
        var cache = new ZitadelMemoryCache();
        var renewer = renewerWithCache((request, timeout) -> json(200,
                "{\"access_token\":\"new\",\"token_type\":\"Bearer\",\"expires_in\":3600,\"refresh_token\":\"next\"}"),
                cache);
        var next = renewer.renew(held("old"));
        var sealed = cache.get("zitadel:renewal:" + Bytes.sha256Url("old"));
        var stored = Json.object(new ZitadelSealer(List.of(ZitadelSecret.of("s".repeat(32)))).open("renewal", sealed));
        assertEquals("next", stored.get("RefreshToken"));
        var slot = Json.map(Json.map(stored.get("Sets")).get(""));
        assertEquals("new", slot.get("AccessToken"));
        assertEquals(next.expiresAt().toString(), slot.get("ExpiresAt"));
        assertEquals("", slot.get("IDToken"));
        assertNull(slot.get("Scopes"));
    }

    @Test
    void refusesASetWithoutARefreshToken() {
        var renewer = renewer((request, timeout) -> ZitadelHttpResponse.of(500));
        var set = new ZitadelTokenSet(ZitadelAccessToken.of("old"), null, null, null, List.of());
        assertEquals(ZitadelErrorCode.RENEWAL_REFUSED, code(() -> renewer.renew(set)));
    }

    @Test
    void asksForTheGivenScopes() {
        var parameters = new ZitadelRefreshGrant(ZitadelRefreshToken.of("refresh-1"), List.of(ZitadelScope.of("a")),
                List.of()).parameters();
        assertEquals("refresh-1", parameters.get("refresh_token"));
        assertEquals("a", parameters.get("scope"));
    }
}
