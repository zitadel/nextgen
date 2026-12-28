package com.zitadel.auth.proof;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import com.zitadel.auth.TestKeys;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.jose.ZitadelPemSigner;
import com.zitadel.auth.port.ZitadelCache;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.testkit.ZitadelProofCheckerContract;
import com.zitadel.auth.testkit.ZitadelProofSenderContract;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.port.ZitadelMemoryCache;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.net.URI;
import java.util.Map;

class DpopTest {
    @Test
    void dPoPVectors() {
        var file = Vectors.file("dpop");
        for (var one : com.zitadel.auth.Vectors.cases("dpop", "cases")) {
            Map<String, Object> c = one.map();
            var clock = new ZitadelFixedClock(Vectors.number(c.get("now")));
            var checker = new ZitadelDPoPChecker(new ZitadelReplayGuard(new ZitadelMemoryCache(100, clock)), null,
                    null, null, false, clock);
            var request = Vectors.request(Vectors.text(c.get("method")), Vectors.text(c.get("url")), Map.of())
                    .withHeader("authorization", "DPoP " + c.get("token"));
            if (c.get("proof") != null) {
                request = request.withHeader("dpop", Vectors.text(c.get("proof")));
            }
            var claims = new ZitadelClaims(c.get("jkt") == null ? Map.of()
                    : Map.of("cnf", Map.of("jkt", c.get("jkt"))));
            var sent = request;
            if ("ok".equals(c.get("result"))) {
                assertDoesNotThrow(() -> checker.check(sent, claims), Vectors.text(c.get("name")));
            } else {
                assertThrows(ZitadelAuthException.class, () -> checker.check(sent, claims),
                        Vectors.text(c.get("name")));
            }
            one.passed();
        }
    }

    @Test
    void dPoPTargets() {
        for (var one : com.zitadel.auth.Vectors.cases("dpop", "targets")) {
            Map<String, Object> c = one.map();
            assertEquals(c.get("htu"), Targets.canonical(URI.create(Vectors.text(c.get("address")))));
            one.passed();
        }
    }

    private static final long AT = 1_700_000_000L;
    private final ZitadelFixedClock clock = new ZitadelFixedClock(AT);

    private static ZitadelDPoPSender sender(long at) {
        var signer = new ZitadelPemSigner(TestKeys.pem(), "ES256", null);
        return new ZitadelDPoPSender(signer, new ZitadelFixedClock(at));
    }

    private ZitadelDPoPChecker checker(ZitadelSealer nonce) {
        return new ZitadelDPoPChecker(new ZitadelReplayGuard(new ZitadelMemoryCache(100, clock)), null, null, nonce,
                false, clock);
    }

    private static ZitadelClaims boundTo(ZitadelDPoPSender sender) {
        return new ZitadelClaims(Map.of("cnf", Map.of("jkt", sender.thumbprint())));
    }

    private static ZitadelHttpRequest bound(ZitadelDPoPSender sender, String nonce) {
        return sender.prove(ZitadelHttpRequest.get("https://api.example.com/orders"), ZitadelAccessToken.of("at"),
                nonce);
    }

    private static String name(Runnable check) {
        try {
            check.run();
            return "ok";
        } catch (ZitadelAuthException e) {
            return e.serverError();
        }
    }

    @Test
    void dPoPSender() {
        var sender = sender(AT);
        assertEquals("ES256", sender.algorithm());
        var in = ZitadelHttpRequest.of("POST", "https://API.example.com:443/orders?page=1");
        var out = sender.prove(in, ZitadelAccessToken.of("token"), "n-1");
        assertNull(in.header("dpop"));
        assertEquals("DPoP token", out.header("authorization"));
        var parts = out.header("dpop").split("\\.");
        var decoder = java.util.Base64.getUrlDecoder();
        var header = Json.object(new String(decoder.decode(parts[0])));
        var claims = Json.object(new String(decoder.decode(parts[1])));
        assertEquals("dpop+jwt", header.get("typ"));
        assertNull(Json.map(header.get("jwk")).get("d"));
        assertEquals("POST", claims.get("htm"));
        assertEquals("https://api.example.com/orders", claims.get("htu"));
        assertEquals(com.zitadel.auth.internal.Bytes.sha256Url("token"), claims.get("ath"));
        assertEquals("n-1", claims.get("nonce"));
        var again = sender.prove(in, null, null);
        var next = Json.object(new String(decoder.decode(again.header("dpop").split("\\.")[1])));
        assertNull(again.header("authorization"));
        assertNull(next.get("ath"));
        assertNull(next.get("nonce"));
        assertNotEquals(claims.get("jti"), next.get("jti"));
        ZitadelProofSenderContract.verify(sender);
    }

    @Test
    void dPoPCheckerContract() {
        var sender = sender(AT);
        ZitadelProofCheckerContract.verify(checker(null), boundTo(sender), () -> bound(sender, null));
    }

    @Test
    void aProofWorksOnce() {
        var ahead = sender(AT + 300);
        var claims = boundTo(ahead);
        var checker = checker(null);
        var request = bound(ahead, null);
        var wrong = new ZitadelHttpRequest("PUT", request.url(), request.headers(), request.body());
        assertThrows(ZitadelAuthException.class, () -> checker.check(wrong, claims));
        checker.check(request, claims);
        for (var later : new long[] {0, 600}) {
            clock.advance(java.time.Duration.ofSeconds(later));
            var error = assertThrows(ZitadelAuthException.class, () -> checker.check(request, claims));
            assertEquals(ZitadelErrorCode.PROOF_REPEATED, error.code());
            assertEquals("invalid_dpop_proof", error.serverError());
        }
        ZitadelCache broken = new ZitadelCache() {
            @Override
            public String get(String key) {
                return null;
            }

            @Override
            public void put(String key, String value, long lifeSeconds) {
            }

            @Override
            public boolean addIfAbsent(String key, long lifeSeconds) {
                throw new IllegalStateException("down");
            }
        };
        var down = new ZitadelDPoPChecker(new ZitadelReplayGuard(broken), null, null, null, false,
                new ZitadelFixedClock(AT + 300));
        var error = assertThrows(ZitadelAuthException.class, () -> down.check(bound(ahead, null), claims));
        assertEquals(ZitadelErrorCode.STORE_UNAVAILABLE, error.code());
    }

    @Test
    void dPoPNonce() {
        var checker = checker(new ZitadelSealer(java.util.List.of(ZitadelSecret.of("0123456789abcdef".repeat(2)))));
        var fixed = new ZitadelFixedClock(AT);
        var sender = new ZitadelDPoPSender(new ZitadelPemSigner(TestKeys.pem(), "ES256", null), clock);
        var claims = boundTo(sender);
        var fresh = assertThrows(ZitadelProofRefusedException.class,
                () -> checker.check(bound(sender, null), claims));
        assertEquals("use_dpop_nonce", fresh.serverError());
        String nonce = header(fresh.headers());
        assertNotNull(nonce);
        assertNull(header(checker.check(bound(sender, nonce), claims)));
        assertEquals("use_dpop_nonce", name(() -> checker.check(bound(sender, "forged"), claims)));
        clock.advance(java.time.Duration.ofMinutes(3));
        assertNotNull(header(checker.check(bound(sender, nonce), claims)), "an old nonce");
        clock.advance(java.time.Duration.ofMinutes(3));
        var expired = assertThrows(ZitadelProofRefusedException.class,
                () -> checker.check(bound(sender, nonce), claims));
        assertEquals("use_dpop_nonce", expired.serverError());
        assertNotNull(header(expired.headers()));
    }

    private static String header(Map<String, String> headers) {
        return headers.entrySet().stream().filter(e -> e.getKey().equalsIgnoreCase("dpop-nonce"))
                .map(Map.Entry::getValue).findFirst().orElse(null);
    }

    @Test
    void aProofNeedsOneTokenOfTheDPoPScheme() {
        var sender = sender(AT);
        var claims = boundTo(sender);
        var good = bound(sender, null);
        java.util.function.BiFunction<String, java.util.List<String>, ZitadelHttpRequest> with = (name, values) -> {
            var headers = new java.util.LinkedHashMap<>(good.headers());
            headers.keySet().removeIf(k -> k.equalsIgnoreCase(name));
            if (values != null) {
                headers.put(name, values);
            }
            return new ZitadelHttpRequest("GET", good.url(), headers, good.body());
        };
        for (var changed : java.util.List.of(
                with.apply("dpop", java.util.List.of(good.header("dpop"), good.header("dpop"))),
                with.apply("authorization", java.util.List.of("Bearer at")),
                with.apply("authorization", null),
                with.apply("authorization", java.util.List.of("DPoP at", "DPoP at")),
                good.withUrl(URI.create("/orders")))) {
            assertThrows(ZitadelAuthException.class, () -> checker(null).check(changed, claims));
        }
        assertThrows(ZitadelAuthException.class,
                () -> checker(null).check(good, new ZitadelClaims(Map.of("cnf", "x"))));
    }

    @Test
    void dPoPConfiguration() {
        var replay = new ZitadelReplayGuard(new ZitadelMemoryCache(1, clock));
        for (var window : java.util.List.of(360L, 0L)) {
            assertThrows(ZitadelAuthException.class,
                    () -> new ZitadelDPoPChecker(replay, null, window, null, false, clock));
        }
        for (var algorithms : java.util.List.of(java.util.List.of("none"), java.util.List.of("HS256"),
                java.util.List.<String>of())) {
            assertThrows(ZitadelAuthException.class,
                    () -> new ZitadelDPoPChecker(replay, algorithms, null, null, false, clock));
        }
        assertThrows(ZitadelAuthException.class, () -> new ZitadelDPoPChecker(null));
        var checker = new ZitadelDPoPChecker(replay, java.util.List.of("EdDSA"), null, null, true, clock);
        assertTrue(checker.allowBearer());
        assertTrue(checker.bindsKey());
        assertEquals(1, checker.algorithms().size());
        var sender = sender(AT);
        assertThrows(ZitadelAuthException.class, () -> checker.check(bound(sender, null), boundTo(sender)));
        assertThrows(ZitadelAuthException.class, () -> new ZitadelDPoPSender(null));
        assertThrows(ZitadelAuthException.class, () -> new ZitadelDPoPSender(new ZitadelPemSigner(rsa())));
    }

    private static String rsa() {
        try {
            var generator = java.security.KeyPairGenerator.getInstance("RSA");
            generator.initialize(2048);
            return "-----BEGIN PRIVATE KEY-----\n" + java.util.Base64.getMimeEncoder()
                    .encodeToString(generator.generateKeyPair().getPrivate().getEncoded())
                    + "\n-----END PRIVATE KEY-----\n";
        } catch (java.security.GeneralSecurityException e) {
            throw new IllegalStateException(e);
        }
    }
}
