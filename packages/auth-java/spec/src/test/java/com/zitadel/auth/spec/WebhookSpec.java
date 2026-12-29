package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelMemoryCache;
import com.zitadel.auth.proof.ZitadelReplayGuard;
import com.zitadel.auth.webhook.ZitadelWebhookVerifier;
import java.time.Instant;
import java.util.HexFormat;
import javax.crypto.Mac;
import javax.crypto.spec.SecretKeySpec;

class WebhookSpec {
    private static final String BODY = "{\"event\":\"user.added\"}";

    private static ZitadelHttpRequest call(Instant at, String sent) throws Exception {
        var request = ZitadelHttpRequest.of("POST", "http://localhost/hook").withBody(sent);
        if (at == null) {
            return request;
        }
        Mac mac = Mac.getInstance("HmacSHA256");
        mac.init(new SecretKeySpec(SEAL.getBytes(), "HmacSHA256"));
        long stamp = at.getEpochSecond();
        return request.withHeader("zitadel-signature",
                "t=" + stamp + ",v1=" + HexFormat.of().formatHex(mac.doFinal((stamp + "." + BODY).getBytes())));
    }

    private static ZitadelWebhookVerifier replayed() {
        return new ZitadelWebhookVerifier(ZitadelSecret.of(SEAL), ZitadelClock.SYSTEM,
                new ZitadelWebhookVerifier.Options(null, null, null,
                        new ZitadelReplayGuard(new ZitadelMemoryCache()), null));
    }

    @Test
    void acceptsASignedCallOnce() throws Exception {
        var verifier = replayed();
        var good = call(Instant.now(), BODY);
        assertEquals(BODY, new String(verifier.verify(good)));
        var error = assertThrows(ZitadelAuthException.class, () -> verifier.verify(good));
        assertEquals(ZitadelErrorCode.WEBHOOK_INVALID, error.code());
    }

    @Test
    void refusesABodyThatWasChanged() throws Exception {
        var verifier = replayed();
        var error = assertThrows(ZitadelAuthException.class,
                () -> verifier.verify(call(Instant.now(), BODY + " ")));
        assertEquals(ZitadelErrorCode.WEBHOOK_INVALID, error.code());
    }

    @Test
    void refusesAnOldCall() throws Exception {
        var verifier = replayed();
        var error = assertThrows(ZitadelAuthException.class,
                () -> verifier.verify(call(Instant.now().minusSeconds(3600), BODY)));
        assertEquals(ZitadelErrorCode.WEBHOOK_INVALID, error.code());
    }

    @Test
    void refusesACallWithoutASignature() throws Exception {
        var verifier = replayed();
        var error = assertThrows(ZitadelAuthException.class, () -> verifier.verify(call(null, BODY)));
        assertEquals(ZitadelErrorCode.WEBHOOK_INVALID, error.code());
    }
}
