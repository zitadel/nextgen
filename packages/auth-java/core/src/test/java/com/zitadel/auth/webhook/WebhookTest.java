package com.zitadel.auth.webhook;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import com.zitadel.auth.TestKeys;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.jose.ZitadelDecrypter;
import com.zitadel.auth.jose.ZitadelJwt;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelMemoryCache;
import com.zitadel.auth.proof.ZitadelReplayGuard;
import java.util.List;
import org.junit.jupiter.api.Test;
import java.util.Map;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.testkit.ZitadelFixedClock;

class WebhookTest {
    @Test
    void webhookVectors() {
        var file = Vectors.file("webhook");
        var verifier = new ZitadelWebhookVerifier(ZitadelSecret.of(Vectors.text(file.get("secret"))),
                new ZitadelFixedClock(Vectors.number(file.get("now"))));
        for (var one : com.zitadel.auth.Vectors.cases("webhook", "cases")) {
            Map<String, Object> c = one.map();
            var request = Vectors.request("POST", "https://app.example.com/hook", java.util.Map.of())
                    .withBody(Vectors.text(c.get("body")));
            if (c.get("header") != null) {
                request = request.withHeader(Vectors.text(file.get("headerName")), Vectors.text(c.get("header")));
            }
            var sent = request;
            if (Boolean.TRUE.equals(c.get("valid"))) {
                assertArrayEquals(sent.body(), verifier.verify(sent), Vectors.text(c.get("name")));
            } else {
                assertThrows(ZitadelAuthException.class, () -> verifier.verify(sent), Vectors.text(c.get("name")));
            }
            one.passed();
        }
    }

    private final ZitadelFixedClock clock = new ZitadelFixedClock(1000);
    private static final ZitadelSecret KEY = ZitadelSecret.of("signing");

    private ZitadelReplayGuard replay() {
        return new ZitadelReplayGuard(new ZitadelMemoryCache(10, clock));
    }

    private static ZitadelHttpRequest call(String key, String body, long at) {
        var mac = Bytes.hmacSha256(Bytes.utf8(key), Bytes.utf8(at + "." + body));
        return ZitadelHttpRequest.of("POST", "https://app.example.com/hook").withBody(body).withHeader(HEADER,
                "t=" + at + ",v1=00,v1=" + java.util.HexFormat.of().formatHex(mac));
    }

    private static final String HEADER = Vectors.text(Vectors.file("webhook").get("headerName"));

    private ZitadelWebhookVerifier verifier(ZitadelWebhookVerifier.Options options) {
        return new ZitadelWebhookVerifier(KEY, clock, options);
    }

    private static void refused(ZitadelWebhookVerifier verifier, ZitadelHttpRequest request) {
        var error = assertThrows(ZitadelAuthException.class, () -> verifier.verify(request), request.text());
        assertEquals(ZitadelErrorCode.WEBHOOK_INVALID, error.code());
    }

    @Test
    void verify() {
        var verifier = verifier(new ZitadelWebhookVerifier.Options(null, 20, null, replay(), null));
        assertEquals("{\"a\":1}", new String(verifier.verify(call("signing", "{\"a\":1}", 1000))));
        var missing = ZitadelHttpRequest.of("POST", "https://app.example.com/hook").withBody("{}");
        for (var request : List.of(call("signing", "{\"a\":1}", 1000), call("other", "{}", 1000),
                call("signing", "{}", -2600), call("signing", "{\"a\":2}", 1000).withBody("{\"a\":3}"), missing,
                call("signing", "{\"a\":\"" + "x".repeat(30) + "\"}", 1000), call("signing", "nonsense", 1000))) {
            refused(verifier, request);
        }
        assertThrows(ZitadelAuthException.class, () -> new ZitadelWebhookVerifier(null, clock));
    }

    @Test
    void aChangedHeaderIsStillAReplay() {
        var verifier = verifier(new ZitadelWebhookVerifier.Options(null, null, null, replay(), null));
        verifier.verify(call("signing", "{}", 1000));
        var again = call("signing", "{}", 1000);
        var headers = new java.util.LinkedHashMap<>(again.headers());
        var value = again.header(HEADER) + ",v1=ff";
        headers.keySet().removeIf(k -> k.equalsIgnoreCase(HEADER));
        headers.put(HEADER, List.of(value));
        refused(verifier, new ZitadelHttpRequest("POST", again.url(), headers, again.body()));
    }

    @Test
    void encryptedBody() {
        var signer = TestKeys.signer();
        var inner = new ZitadelJwt().sign(Map.of("user", "ada"), signer);
        record Case(String inner, String body, boolean ok) {
        }
        for (var c : List.of(new Case(inner, "a.b.c.d.e", true), new Case(inner, "{\"user\":\"ada\"}", false),
                new Case(inner, "x.y.z.w.v", false), new Case("{\"user\":\"ada\"}", "a.b.c.d.e", false),
                new Case(inner.substring(0, inner.length() - 4) + "AAAA", "a.b.c.d.e", false))) {
            ZitadelDecrypter opens = token -> {
                if (!token.equals("a.b.c.d.e")) {
                    throw new IllegalStateException("cannot open");
                }
                return c.inner();
            };
            var verifier = verifier(new ZitadelWebhookVerifier.Options(null, null, opens, null,
                    id -> List.of(signer.publicKey())));
            var request = call("signing", c.body(), 1000);
            if (c.ok()) {
                assertEquals("{\"user\":\"ada\"}", new String(verifier.verify(request)));
            } else {
                refused(verifier, request);
            }
        }
        assertThrows(ZitadelAuthException.class,
                () -> verifier(new ZitadelWebhookVerifier.Options(null, null, token -> "", null, null)));
    }

    @Test
    void aReplayAtTheLastMomentIsRefused() {
        var verifier = verifier(new ZitadelWebhookVerifier.Options(60L, null, null, replay(), null));
        verifier.verify(call("signing", "{}", 1060));
        clock.advance(java.time.Duration.ofMinutes(2));
        refused(verifier, call("signing", "{}", 1060));
    }
}
