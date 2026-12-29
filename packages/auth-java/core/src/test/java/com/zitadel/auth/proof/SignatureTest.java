package com.zitadel.auth.proof;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.internal.Json;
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
    private static final String HTTP_SIGNATURE =
            "{\"cases\":[{\"name\":\"get\",\"method\":\"GET\",\"url\":\"https://shop.example.com/orders?page=2\"," +
            "\"headers\":{\"Signature\":\"sig1=:QvUL3oseRBLBrYYnqAwD2APbCQGMpZp90XRZYOejBMfitrsuGhl7pgrqpa5keYHUq" +
            "ffkiFYRR9ed5BwnvlfXrg==:\",\"Signature-Input\":\"sig1=(\\\"@method\\\" \\\"@authority\\\" \\\"@path" +
            "\\\" \\\"@query\\\");created=1800000000;keyid=\\\"ec-1\\\";alg=\\\"ecdsa-p256-sha256\\\";tag=\\\"age" +
            "nt\\\"\"},\"valid\":true},{\"name\":\"post with body\",\"method\":\"POST\",\"url\":\"https://shop.ex" +
            "ample.com/orders\",\"headers\":{\"Content-Digest\":\"sha-256=:AVq9f1zFei3ZS3WQ8ErYCEJzkF7jPsXOvq5iJ2" +
            "qX+GI=:\",\"Signature\":\"sig1=:QlCCO4sLh37U2ejEXHejgH7b/FjqRj+uesJlUd06znblhryM6LAsSi0dmec3du07XA/G" +
            "o0E/EcUIt1vdXxFruw==:\",\"Signature-Input\":\"sig1=(\\\"@method\\\" \\\"@authority\\\" \\\"@path\\\"" +
            " \\\"@query\\\" \\\"content-digest\\\");created=1800000000;keyid=\\\"ec-1\\\";alg=\\\"ecdsa-p256-sha" +
            "256\\\";tag=\\\"agent\\\"\"},\"body\":\"{\\\"a\\\":1}\",\"valid\":true},{\"name\":\"other method\"," +
            "\"method\":\"DELETE\",\"url\":\"https://shop.example.com/orders?page=2\",\"headers\":{\"Signature\":" +
            "\"sig1=:QvUL3oseRBLBrYYnqAwD2APbCQGMpZp90XRZYOejBMfitrsuGhl7pgrqpa5keYHUqffkiFYRR9ed5BwnvlfXrg==:\"," +
            "\"Signature-Input\":\"sig1=(\\\"@method\\\" \\\"@authority\\\" \\\"@path\\\" \\\"@query\\\");created" +
            "=1800000000;keyid=\\\"ec-1\\\";alg=\\\"ecdsa-p256-sha256\\\";tag=\\\"agent\\\"\"},\"valid\":false},{" +
            "\"name\":\"other host\",\"method\":\"GET\",\"url\":\"https://evil.example.com/orders?page=2\",\"head" +
            "ers\":{\"Signature\":\"sig1=:QvUL3oseRBLBrYYnqAwD2APbCQGMpZp90XRZYOejBMfitrsuGhl7pgrqpa5keYHUqffkiFY" +
            "RR9ed5BwnvlfXrg==:\",\"Signature-Input\":\"sig1=(\\\"@method\\\" \\\"@authority\\\" \\\"@path\\\" \\" +
            "\"@query\\\");created=1800000000;keyid=\\\"ec-1\\\";alg=\\\"ecdsa-p256-sha256\\\";tag=\\\"agent\\\"" +
            "\"},\"valid\":false},{\"name\":\"other query\",\"method\":\"GET\",\"url\":\"https://shop.example.com" +
            "/orders?page=3\",\"headers\":{\"Signature\":\"sig1=:QvUL3oseRBLBrYYnqAwD2APbCQGMpZp90XRZYOejBMfitrsu" +
            "Ghl7pgrqpa5keYHUqffkiFYRR9ed5BwnvlfXrg==:\",\"Signature-Input\":\"sig1=(\\\"@method\\\" \\\"@authori" +
            "ty\\\" \\\"@path\\\" \\\"@query\\\");created=1800000000;keyid=\\\"ec-1\\\";alg=\\\"ecdsa-p256-sha256" +
            "\\\";tag=\\\"agent\\\"\"},\"valid\":false},{\"name\":\"changed body\",\"method\":\"POST\",\"url\":\"" +
            "https://shop.example.com/orders\",\"headers\":{\"Content-Digest\":\"sha-256=:AVq9f1zFei3ZS3WQ8ErYCEJ" +
            "zkF7jPsXOvq5iJ2qX+GI=:\",\"Signature\":\"sig1=:QlCCO4sLh37U2ejEXHejgH7b/FjqRj+uesJlUd06znblhryM6LAsS" +
            "i0dmec3du07XA/Go0E/EcUIt1vdXxFruw==:\",\"Signature-Input\":\"sig1=(\\\"@method\\\" \\\"@authority\\" +
            "\" \\\"@path\\\" \\\"@query\\\" \\\"content-digest\\\");created=1800000000;keyid=\\\"ec-1\\\";alg=\\" +
            "\"ecdsa-p256-sha256\\\";tag=\\\"agent\\\"\"},\"body\":\"{\\\"a\\\":2}\",\"valid\":false},{\"name\":" +
            "\"no signature\",\"method\":\"GET\",\"url\":\"https://shop.example.com/orders?page=2\",\"headers\":{" +
            "\"Signature-Input\":\"sig1=(\\\"@method\\\" \\\"@authority\\\" \\\"@path\\\" \\\"@query\\\");created" +
            "=1800000000;keyid=\\\"ec-1\\\";alg=\\\"ecdsa-p256-sha256\\\";tag=\\\"agent\\\"\"},\"valid\":false},{" +
            "\"name\":\"expires later\",\"method\":\"GET\",\"url\":\"https://shop.example.com/orders?page=2\",\"h" +
            "eaders\":{\"Signature\":\"sig1=:NIuier8NMAEIcB5g7lS0ybHpMP/p5mmURFTn3nbAcPhoBadAK9SURd8np1nyNJGCaywd" +
            "RBc5asJDP44BlX8oZw==:\",\"Signature-Input\":\"sig1=(\\\"@method\\\" \\\"@authority\\\" \\\"@path\\\"" +
            " \\\"@query\\\");created=1800000000;expires=1800000030;keyid=\\\"ec-2\\\";alg=\\\"ecdsa-p256-sha256" +
            "\\\";tag=\\\"agent\\\"\"},\"valid\":true},{\"name\":\"expired by its own parameter\",\"method\":\"GE" +
            "T\",\"url\":\"https://shop.example.com/orders?page=2\",\"headers\":{\"Signature\":\"sig1=:PuN6Qqhx9S" +
            "Y2z1F6HXxvhSOn99zH/MdtSN1dXRB3bIok+Xb7PLz89mS8Yu2fJKF4FNinowYS38IbjKrIcfTbkA==:\",\"Signature-Input" +
            "\":\"sig1=(\\\"@method\\\" \\\"@authority\\\" \\\"@path\\\" \\\"@query\\\");created=1800000000;expir" +
            "es=1799999970;keyid=\\\"ec-2\\\";alg=\\\"ecdsa-p256-sha256\\\";tag=\\\"agent\\\"\"},\"valid\":false}" +
            ",{\"name\":\"expires that is not a number\",\"method\":\"GET\",\"url\":\"https://shop.example.com/or" +
            "ders?page=2\",\"headers\":{\"Signature\":\"sig1=:shWqhSc0ukRtJShx7Tm5CKz7cBsGLvXrNcSvwW+/NkfscMj8rOw" +
            "5d5aZJvOyenNiC66DuHXzjZoA9wruET/SmQ==:\",\"Signature-Input\":\"sig1=(\\\"@method\\\" \\\"@authority" +
            "\\\" \\\"@path\\\" \\\"@query\\\");created=1800000000;expires=soon;keyid=\\\"ec-2\\\";alg=\\\"ecdsa-" +
            "p256-sha256\\\";tag=\\\"agent\\\"\"},\"valid\":false}],\"jwks\":{\"keys\":[{\"use\":\"sig\",\"kty\":" +
            "\"EC\",\"kid\":\"ec-1\",\"crv\":\"P-256\",\"alg\":\"ES256\",\"x\":\"DB39wf8werXn6Yahl3T5FmjUe6EJwF3y" +
            "628cx3TqfOM\",\"y\":\"sSIig7XdNunVc1l-ok3zhfTzWg5gr-Uvl4qnP-PBOzM\"},{\"use\":\"sig\",\"kty\":\"EC\"" +
            ",\"x\":\"8rHJfdSBB109vCgKUOzhMbeH2cc-SOSbe7bYav5sado\",\"y\":\"5fcybzsB2qexlD8cnNO1en6lgMYWhXswgwun5" +
            "dPOwBo\",\"crv\":\"P-256\",\"kid\":\"ec-2\",\"alg\":\"ES256\"}]},\"maxAgeSeconds\":60,\"now\":180000" +
            "0000}";

    private static ZitadelHttpRequest httpRequest(String method, String url, Object headers) {
        var request = ZitadelHttpRequest.of(method, url);
        for (var header : Json.map(headers).entrySet()) {
            request = request.withHeader(header.getKey(), (String) header.getValue());
        }
        return request;
    }

    @Test
    void signatureCases() {
        var file = Json.object(HTTP_SIGNATURE);
        var keys = Json.list(Json.map(file.get("jwks")).get("keys")).stream().map(Json::map).map(k -> new ZitadelPublicKey(k,
                Json.text(k.get("alg")), ZitadelKeyId.of(Json.text(k.get("kid"))))).toList();
        for (var one : Json.list(file.get("cases"))) {
            Map<String, Object> c = Json.map(one);
            var checker = new ZitadelHttpSignatureChecker(keys,
                    new ZitadelFixedClock(((Number) file.get("now")).longValue()));
            var request = httpRequest(Json.text(c.get("method")), Json.text(c.get("url")), c.get("headers"));
            if (c.get("body") != null) {
                request = request.withBody(Json.text(c.get("body")));
            }
            var sent = request;
            var claims = new ZitadelClaims(Map.of());
            if (Boolean.TRUE.equals(c.get("valid"))) {
                assertDoesNotThrow(() -> checker.check(sent, claims), Json.text(c.get("name")));
            } else {
                assertThrows(ZitadelAuthException.class, () -> checker.check(sent, claims),
                        Json.text(c.get("name")));
            }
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

    @Test
    void refusesABodyThatWasAddedToASignedRequest() {
        var signed = sender().prove(ZitadelHttpRequest.get(ORDERS), null, null);
        var added = method(signed.withBody("x"), "POST");
        assertEquals(ZitadelErrorCode.PROOF_INVALID, code(() -> checker().check(added, NONE)));
    }

    @Test
    void acceptsARepeatedRequestWhenTheReplayCheckIsOff() {
        var checker = new ZitadelHttpSignatureChecker(List.of(key.publicKey()), clock, 60, null);
        var request = sender().prove(ZitadelHttpRequest.get(ORDERS), null, null);
        assertDoesNotThrow(() -> checker.check(request, NONE));
        assertDoesNotThrow(() -> checker.check(request, NONE));
    }

    @Test
    void refusesABodyOver1MiB() {
        var big = ZitadelHttpRequest.of("POST", ORDERS).withBody(new byte[(1 << 20) + 1]);
        assertEquals(ZitadelErrorCode.PROOF_INVALID, code(() -> sender().prove(big, null, null)));
    }

    @Test
    void needsAKey() {
        var error = assertThrows(ZitadelAuthException.class, () -> new ZitadelHttpSignatureChecker(List.of()));
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
        assertEquals("keys", error.field());
    }

    @Test
    void doesNotSignMoreThan64KiB() {
        var huge = ZitadelHttpRequest.get("https://api.example.com/" + "a".repeat(65_536));
        assertEquals(ZitadelErrorCode.CREDENTIAL_FAILED, code(() -> sender().prove(huge, null, null)));
    }

    @Test
    void acceptsDigits() {
        var signed = sender().prove(ZitadelHttpRequest.get(ORDERS), null, null);
        assertDoesNotThrow(() -> checker().check(signed, NONE));
    }

    @Test
    void refusesAnythingButDigitsInTheCreatedTime() {
        var signed = sender().prove(ZitadelHttpRequest.get(ORDERS), null, null);
        var input = signed.header("signature-input");
        for (var change : List.of("%s.0", "%se0", "+%s", "0x3e8", "\"%s\"")) {
            var altered = signed.withHeader("signature-input",
                    input.replaceFirst("created=(\\d+)", "created=" + String.format(change, "1000")));
            assertEquals(ZitadelErrorCode.PROOF_INVALID, code(() -> checker().check(altered, NONE)), change);
        }
    }
}
