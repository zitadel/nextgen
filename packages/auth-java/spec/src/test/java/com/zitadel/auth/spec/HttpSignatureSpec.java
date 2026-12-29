package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelMemoryCache;
import com.zitadel.auth.proof.ZitadelHttpSignatureChecker;
import com.zitadel.auth.proof.ZitadelHttpSignatureSender;
import java.util.List;
import java.util.Map;

class HttpSignatureSpec {
    private static final ZitadelHttpRequest UNSIGNED = ZitadelHttpRequest.get("https://orders.example.com/x");

    @Test
    void refusesARequestThatWasSentBefore() {
        var key = signer();
        var checker = new ZitadelHttpSignatureChecker(List.of(key.publicKey()), ZitadelClock.SYSTEM);
        var signed = new ZitadelHttpSignatureSender(key).prove(UNSIGNED, null, "");
        checker.check(signed, new ZitadelClaims(Map.of()));
        var error = assertThrows(RuntimeException.class, () -> checker.check(signed, new ZitadelClaims(Map.of())));
        assertTrue(error.getClass().getSimpleName().contains("Refused")
                || error instanceof ZitadelAuthException refused && refused.code() == ZitadelErrorCode.PROOF_REPEATED,
                error.toString());
    }

    @Test
    void refusesARequestWhoseBodyWasChanged() {
        var key = signer();
        var checker = new ZitadelHttpSignatureChecker(List.of(key.publicKey()), ZitadelClock.SYSTEM);
        var signed = new ZitadelHttpSignatureSender(key).prove(UNSIGNED, null, "");
        assertThrows(RuntimeException.class, () -> checker.check(signed.withBody("[]"), new ZitadelClaims(Map.of())));
    }

    @Test
    void needsTheSignatureWhenTheApiChecksIt() {
        var key = signer();
        var checker = new ZitadelHttpSignatureChecker(List.of(key.publicKey()), ZitadelClock.SYSTEM);
        assertThrows(RuntimeException.class, () -> checker.check(UNSIGNED, new ZitadelClaims(Map.of())));
        var signed = new ZitadelHttpSignatureSender(key).prove(UNSIGNED, null, "");
        checker.check(signed, new ZitadelClaims(Map.of()));
        var changed = new ZitadelHttpRequest("DELETE", signed.url(), signed.headers(), signed.body());
        assertThrows(RuntimeException.class, () -> checker.check(changed, new ZitadelClaims(Map.of())));
    }
}
