package com.zitadel.auth.proof;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import com.zitadel.auth.TestKeys;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.jose.ZitadelPemSigner;
import com.zitadel.auth.jose.ZitadelThumbprint;
import com.zitadel.auth.port.ZitadelHttpRequest;
import java.net.URI;
import java.time.Duration;
import java.util.List;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.identifier.ZitadelKeyId;
import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.jose.ZitadelPublicKey;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.util.Map;

class SignatureTest {
    @Test
    void signatureVectors() {
        var file = Vectors.file("http_signature");
        var keys = Vectors.list(Vectors.map(file.get("jwks")).get("keys")).stream().map(k -> new ZitadelPublicKey(k,
                Vectors.text(k.get("alg")), ZitadelKeyId.of(Vectors.text(k.get("kid"))))).toList();
        for (var one : com.zitadel.auth.Vectors.cases("http_signature", "cases")) {
            Map<String, Object> c = one.map();
            var checker = new ZitadelHttpSignatureChecker(keys,
                    new ZitadelFixedClock(Vectors.number(file.get("now"))));
            var request = Vectors.request(Vectors.text(c.get("method")), Vectors.text(c.get("url")), c.get("headers"));
            if (c.get("body") != null) {
                request = request.withBody(Vectors.text(c.get("body")));
            }
            var sent = request;
            var claims = new ZitadelClaims(Map.of());
            if (Boolean.TRUE.equals(c.get("valid"))) {
                assertDoesNotThrow(() -> checker.check(sent, claims), Vectors.text(c.get("name")));
            } else {
                assertThrows(ZitadelAuthException.class, () -> checker.check(sent, claims),
                        Vectors.text(c.get("name")));
            }
            one.passed();
        }
    }

    private final ZitadelFixedClock clock = new ZitadelFixedClock(1000);
    private final ZitadelPemSigner key = new ZitadelPemSigner(TestKeys.pem(), "ES256", ZitadelKeyId.of("agent"));
    private static final ZitadelClaims NONE = new ZitadelClaims(Map.of());
    private static final String ORDERS = "https://shop.example.com/orders";

    private ZitadelHttpSignatureChecker checker() {
        return new ZitadelHttpSignatureChecker(List.of(key.publicKey()), clock);
    }

    private ZitadelHttpSignatureSender sender() {
        return new ZitadelHttpSignatureSender(key, "agent-order", clock);
    }

    private static ZitadelErrorCode code(org.junit.jupiter.api.function.Executable run) {
        return assertThrows(ZitadelAuthException.class, run).code();
    }

    private static ZitadelHttpRequest without(ZitadelHttpRequest request, String header) {
        var headers = new java.util.LinkedHashMap<>(request.headers());
        headers.keySet().removeIf(k -> k.equalsIgnoreCase(header));
        return new ZitadelHttpRequest(request.method(), request.url(), headers, request.body());
    }

    private static ZitadelHttpRequest method(ZitadelHttpRequest request, String method) {
        return new ZitadelHttpRequest(method, request.url(), request.headers(), request.body());
    }

    private ZitadelHttpRequest signed(String method, String body, String type) {
        var request = ZitadelHttpRequest.of(method, ORDERS);
        if (!body.isEmpty()) {
            request = request.withBody(body);
        }
        if (type != null) {
            request = request.withHeader("content-type", type);
        }
        return sender().prove(request, null, null);
    }

    @Test
    void signature() {
        var checker = checker();
        java.util.function.Supplier<ZitadelHttpRequest> signed = () -> sender().prove(
                ZitadelHttpRequest.of("POST", ORDERS + "?a=1").withBody("{\"n\":1}"), ZitadelAccessToken.of("at"),
                null);
        var good = signed.get();
        checker.check(good, NONE);
        assertEquals("{\"n\":1}", good.text());
        assertEquals(ZitadelErrorCode.PROOF_REPEATED, code(() -> checker.check(good, NONE)));
        clock.advance(Duration.ofSeconds(1));
        var next = signed.get();
        for (var changed : List.of(method(next, "PUT"),
                next.withUrl(URI.create("https://evil.example.com/orders?a=1")),
                next.withUrl(URI.create(ORDERS + "?a=2")), next.withHeader("authorization", "Bearer other"),
                next.withBody("{\"n\":2}"), without(next, "content-digest"))) {
            assertEquals(ZitadelErrorCode.PROOF_INVALID, code(() -> checker.check(changed, NONE)));
        }
        var late = signed.get();
        clock.advance(Duration.ofMinutes(2));
        assertEquals(ZitadelErrorCode.PROOF_INVALID, code(() -> checker.check(late, NONE)));
        assertEquals(ZitadelErrorCode.PROOF_INVALID,
                code(() -> checker.check(ZitadelHttpRequest.get("https://shop.example.com/"), NONE)));
        var ported = sender().prove(ZitadelHttpRequest.get("https://shop.example.com:443/orders"), null, null);
        checker.check(ported.withUrl(URI.create(ORDERS)), NONE);
    }

    @Test
    void aSecondFormOfTheSignatureIsStillAReplay() {
        var checker = checker();
        var out = sender().prove(ZitadelHttpRequest.get(ORDERS), ZitadelAccessToken.of("at"), null);
        checker.check(out, NONE);
        var header = out.header("signature");
        var raw = java.util.Base64.getDecoder()
                .decode(header.substring(header.indexOf(':') + 1, header.length() - 1));
        var order = new java.math.BigInteger("FFFFFFFF00000000FFFFFFFFFFFFFFFFBCE6FAADA7179E84F3B9CAC2FC632551", 16);
        var other = order.subtract(new java.math.BigInteger(1, java.util.Arrays.copyOfRange(raw, 32, 64)))
                .toByteArray();
        java.util.Arrays.fill(raw, 32, 64, (byte) 0);
        int length = Math.min(other.length, 32);
        System.arraycopy(other, other.length - length, raw, 64 - length, length);
        var again = out.withHeader("signature", "sig1=:" + java.util.Base64.getEncoder().encodeToString(raw) + ":");
        assertEquals(ZitadelErrorCode.PROOF_REPEATED, code(() -> checker.check(again, NONE)));
    }

    @Test
    void replayProtectionIsOnByDefault() {
        var checker = new ZitadelHttpSignatureChecker(List.of(key.publicKey()));
        var sender = new ZitadelHttpSignatureSender(key);
        var first = sender.prove(ZitadelHttpRequest.get(ORDERS), null, null);
        checker.check(first, NONE);
        assertEquals(ZitadelErrorCode.PROOF_REPEATED, code(() -> checker.check(first, NONE)));
        checker.check(sender.prove(ZitadelHttpRequest.get(ORDERS), null, null), NONE);
    }

    @Test
    void aBoundTokenNeedsTheKeyOfTheSignature() {
        var checker = checker();
        var own = ZitadelThumbprint.of(key.publicKey());
        Map<Object, Boolean> cases = Map.of(Map.of("jkt", own), true, Map.of("jkt", "other"), false,
                Map.of("x5t#S256", "abc"), false, Map.of(), false);
        cases.forEach((binding, ok) -> {
            var claims = new ZitadelClaims(Map.of("cnf", binding));
            var out = sender().prove(ZitadelHttpRequest.get(ORDERS), null, null);
            if (ok) {
                checker.check(out, claims);
            } else {
                assertThrows(ZitadelAuthException.class, () -> checker.check(out, claims), binding.toString());
            }
        });
    }

    @Test
    void aReplayAtTheLastMomentIsRefused() {
        var ahead = new ZitadelHttpSignatureSender(key, null, new ZitadelFixedClock(1060));
        var checker = checker();
        var signed = ahead.prove(ZitadelHttpRequest.get(ORDERS), null, null);
        checker.check(signed, NONE);
        clock.advance(Duration.ofMinutes(2));
        assertEquals(ZitadelErrorCode.PROOF_REPEATED, code(() -> checker.check(signed, NONE)));
    }

    @Test
    void anEmptyBodyHasADigest() {
        var checker = checker();
        for (var verb : List.of("POST", "PUT", "PATCH")) {
            var request = signed(verb, "", null);
            assertNotNull(request.header("content-digest"), verb);
            assertTrue(request.header("signature-input").contains("\"content-digest\""), verb);
            checker.check(request, NONE);
        }
        var added = signed("GET", "", null).withHeader("content-digest", "sha-256=:AAAA:");
        var taken = signed("DELETE", "{\"a\":1}", null).withBody(new byte[0]);
        var bare = method(signed("GET", "", null), "POST");
        for (var request : List.of(added, taken, bare, signed("POST", "--x--", "multipart/form-data; boundary=x"),
                signed("POST", "--x--", " Multipart/Mixed; boundary=x"))) {
            assertThrows(ZitadelAuthException.class, () -> checker.check(request, NONE));
        }
    }
}
