package com.zitadel.auth.webhook;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.TestKeys;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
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
    private static final String WEBHOOK =
            "{\"cases\":[{\"name\":\"valid\",\"header\":\"t=1800000000,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592" +
            "ddc938f60a615da213dedd1a3\",\"body\":\"{\\\"event\\\":\\\"user.created\\\"}\",\"valid\":true},{\"nam" +
            "e\":\"second signature matches\",\"header\":\"t=1800000000,v1=00,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa4" +
            "43ae592ddc938f60a615da213dedd1a3\",\"body\":\"{\\\"event\\\":\\\"user.created\\\"}\",\"valid\":true}" +
            ",{\"name\":\"changed body\",\"header\":\"t=1800000000,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc9" +
            "38f60a615da213dedd1a3\",\"body\":\"{\\\"event\\\":\\\"user.created\\\"} \",\"valid\":false},{\"name" +
            "\":\"old\",\"header\":\"t=1799999699,v1=579a357686e0a21dc7339e2f8b8c90a405127fda915de0b72ef6202b51ca" +
            "2aea\",\"body\":\"{\\\"event\\\":\\\"user.created\\\"}\",\"valid\":false},{\"name\":\"future\",\"hea" +
            "der\":\"t=1800000301,v1=0309d909d848bec6902b7135f2372c751e5dbecc5e3a971fc27a8f6143dbbc67\",\"body\":" +
            "\"{\\\"event\\\":\\\"user.created\\\"}\",\"valid\":false},{\"name\":\"no time\",\"header\":\"v1=ce2f" +
            "1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3\",\"body\":\"{\\\"event\\\":\\\"user.cr" +
            "eated\\\"}\",\"valid\":false},{\"name\":\"no signature\",\"header\":\"t=1800000000\",\"body\":\"{\\" +
            "\"event\\\":\\\"user.created\\\"}\",\"valid\":false},{\"name\":\"not JSON\",\"header\":\"t=180000000" +
            "0,v1=adc4ba224346f38053231b23e084113196a32df10ad1bca69b8a664b1b2aeae5\",\"body\":\"x\",\"valid\":fal" +
            "se}],\"headerName\":\"ZITADEL-Signature\",\"now\":1800000000,\"secret\":\"0123456789abcdef0123456789" +
            "abcdef\",\"toleranceSeconds\":300}";

    @Test
    void webhookVectors() {
        var file = Json.object(WEBHOOK);
        var verifier = new ZitadelWebhookVerifier(ZitadelSecret.of(Json.text(file.get("secret"))),
                new ZitadelFixedClock(((Number) file.get("now")).longValue()),
                new ZitadelWebhookVerifier.Options(null, null, null, null, null, false));
        for (var one : Json.list(file.get("cases"))) {
            Map<String, Object> c = Json.map(one);
            var request = ZitadelHttpRequest.of("POST", "https://app.example.com/hook")
                    .withBody(Json.text(c.get("body")));
            if (c.get("header") != null) {
                request = request.withHeader(Json.text(file.get("headerName")), Json.text(c.get("header")));
            }
            var sent = request;
            if (Boolean.TRUE.equals(c.get("valid"))) {
                assertArrayEquals(sent.body(), verifier.verify(sent), Json.text(c.get("name")));
            } else {
                assertThrows(ZitadelAuthException.class, () -> verifier.verify(sent), Json.text(c.get("name")));
            }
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

    private static final String HEADER = Json.text(Json.object(WEBHOOK).get("headerName"));

    private ZitadelWebhookVerifier verifier(ZitadelWebhookVerifier.Options options) {
        return new ZitadelWebhookVerifier(KEY, clock, options);
    }

    private static void refused(ZitadelWebhookVerifier verifier, ZitadelHttpRequest request) {
        var error = assertThrows(ZitadelAuthException.class, () -> verifier.verify(request), request.text());
        assertEquals(ZitadelErrorCode.WEBHOOK_INVALID, error.code());
    }

    @Test
    void returnsTheSignedBody() {
        var verifier = verifier(new ZitadelWebhookVerifier.Options(null, 20, null, replay(), null));
        assertEquals("{\"a\":1}", new String(verifier.verify(call("signing", "{\"a\":1}", 1000))));
    }

    @Test
    void refusesACall() {
        var verifier = verifier(new ZitadelWebhookVerifier.Options(null, 20, null, replay(), null));
        var missing = ZitadelHttpRequest.of("POST", "https://app.example.com/hook").withBody("{}");
        for (var request : List.of(call("other", "{}", 1000), call("signing", "{}", -2600),
                call("signing", "{}", 1301), call("signing", "{\"a\":2}", 1000).withBody("{\"a\":3}"), missing,
                call("signing", "{\"a\":\"" + "x".repeat(30) + "\"}", 1000), call("signing", "nonsense", 1000),
                call("signing", "a.b.c.d.e", 1000))) {
            refused(verifier, request);
        }
    }

    @Test
    void refusesANullSecret() {
        assertThrows(ZitadelAuthException.class, () -> new ZitadelWebhookVerifier(null, clock));
    }

    @Test
    void passesWhenOneOfManySignaturesMatches() {
        var verifier = verifier(new ZitadelWebhookVerifier.Options(null, null, null, replay(), null));
        assertEquals("{}", new String(verifier.verify(call("signing", "{}", 1000))));
    }

    @Test
    void isRefusedWhenNoneOfManySignaturesMatches() {
        var verifier = verifier(new ZitadelWebhookVerifier.Options(null, null, null, replay(), null));
        refused(verifier, call("other", "{}", 1000));
    }

    @Test
    void refusesABodyThatIsNotEncrypted() {
        var verifier = verifier(new ZitadelWebhookVerifier.Options(null, null, token -> "", null, id -> List.of()));
        refused(verifier, call("signing", "{\"a\":1}", 1000));
    }

    @Test
    void refusesARepeatedCallAndOneWithoutASignature() {
        var verifier = verifier(new ZitadelWebhookVerifier.Options(null, null, null, replay(), null));
        verifier.verify(call("signing", "1", 1000));
        refused(verifier, call("signing", "1", 1000));
        refused(verifier, ZitadelHttpRequest.of("POST", "https://app.example.com/hook").withBody("a"));
    }

    @Test
    void isRefused() {
        var key = "k".repeat(32);
        var verifier = new ZitadelWebhookVerifier(ZitadelSecret.of(key), new ZitadelFixedClock(1000));
        refused(verifier, call(key, "plain", 1000));
    }

    @Test
    void refusesAWrongOption() {
        assertEquals("tolerance", assertThrows(ZitadelAuthException.class,
                () -> new ZitadelWebhookVerifier(KEY, clock, new ZitadelWebhookVerifier.Options(0L, null, null, null,
                        null))).field());
        assertEquals("bodyLimit", assertThrows(ZitadelAuthException.class,
                () -> new ZitadelWebhookVerifier(KEY, clock, new ZitadelWebhookVerifier.Options(null, 0, null, null,
                        null))).field());
        assertEquals("decrypter", assertThrows(ZitadelAuthException.class,
                () -> new ZitadelWebhookVerifier(KEY, clock, new ZitadelWebhookVerifier.Options(null, null,
                        token -> "", null, null))).field());
        assertEquals("decrypter", assertThrows(ZitadelAuthException.class,
                () -> new ZitadelWebhookVerifier(KEY, clock, new ZitadelWebhookVerifier.Options(null, null, null,
                        null, id -> List.of()))).field());
    }

    @Test
    void refusesARepeatedCallWithoutAConfiguredGuard() {
        var verifier = verifier(ZitadelWebhookVerifier.Options.defaults());
        verifier.verify(call("signing", "{}", 1000));
        refused(verifier, call("signing", "{}", 1000));
    }

    @Test
    void acceptsARepeatedCallWhenTheGuardIsOff() {
        var verifier = verifier(new ZitadelWebhookVerifier.Options(null, null, null, null, null, false));
        verifier.verify(call("signing", "{}", 1000));
        assertEquals("{}", new String(verifier.verify(call("signing", "{}", 1000))));
    }

    @Test
    void isRefusedWhenTheHeaderHasOneMoreSignature() {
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
    void opensAnEncryptedBodyOnlyWithAGoodSignatureInside() {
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
    void passesOnThatTheKeysCannotBeReadNow() {
        var inner = new ZitadelJwt().sign(Map.of("user", "ada"), TestKeys.signer());
        ZitadelDecrypter opens = token -> inner;
        var verifier = verifier(new ZitadelWebhookVerifier.Options(null, null, opens, null,
                id -> {
                    throw new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE);
                }));
        var error = assertThrows(ZitadelAuthException.class,
                () -> verifier.verify(call("signing", "a.b.c.d.e", 1000)));
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code());
    }

    @Test
    void isRefusedAtTheLastMomentOfItsWindow() {
        var verifier = verifier(new ZitadelWebhookVerifier.Options(60L, null, null, replay(), null));
        verifier.verify(call("signing", "{}", 1060));
        clock.advance(java.time.Duration.ofMinutes(2));
        refused(verifier, call("signing", "{}", 1060));
    }
}
