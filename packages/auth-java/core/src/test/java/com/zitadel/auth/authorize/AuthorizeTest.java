package com.zitadel.auth.authorize;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.port.ZitadelRandom;
import java.time.Instant;
import static org.junit.jupiter.api.Assertions.*;
import org.junit.jupiter.api.Test;
import java.util.Map;
import com.zitadel.auth.internal.Bytes;

class AuthorizeTest {
    private static final String PKCE_CASES =
            "[{\"verifier\":\"dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk\",\"challenge\":\"E9Melhoa2OwvFrEMTJguC" +
            "HaoeK1t8URWbuGJSstw-cM\"},{\"verifier\":\"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\",\"challenge" +
            "\":\"ZtNPunH49FD35FWYhT5Tv8I7vRKQJ8uxMaL0_9eHjNA\"},{\"verifier\":\"0123456789-._~ABCDEFGHIJKLMNOPQR" +
            "STUVWXYZabcdefgh\",\"challenge\":\"i_caBufRJjOkDKFmp-Kjis2bTbI-Qv4ZqkKLiIwoPp8\"}]";

    @Test
    void pKCECases() {
        for (var one : Json.list(Json.parse(PKCE_CASES))) {
            Map<String, Object> c = Json.map(one);
            assertEquals(c.get("challenge"), Bytes.sha256Url(Json.text(c.get("verifier"))));
        }
    }

    private static final ZitadelAuthorizeRequest REQUEST = new ZitadelAuthorizeRequest(new Params(), null, null, null);

    private static ZitadelAuthorizeAnswer answer(String state, boolean required, String... pairs) {
        var params = new Params();
        for (int i = 0; i < pairs.length; i += 2) {
            params.set(pairs[i], pairs[i + 1]);
        }
        return new ZitadelAuthorizeAnswer(params, state, null, null, "i", required);
    }

    private static ZitadelErrorCode code(org.junit.jupiter.api.function.Executable run) {
        return assertThrows(ZitadelAuthException.class, run).code();
    }

    @Test
    void pKCEVectorOfRFC7636() {
        assertEquals("E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM",
                Bytes.sha256Url("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"));
    }

    @Test
    void stateStep() {
        var step = new ZitadelStateStep(ZitadelRandom.secure());
        var request = step.prepare(REQUEST);
        assertNotNull(request.state());
        assertNotNull(request.nonce());
        assertNotEquals(request.state(), request.nonce());
        step.accept(answer(request.state(), false, "state", request.state()));
        for (var other : java.util.List.of("other", "")) {
            assertEquals(ZitadelErrorCode.CALLBACK_INVALID,
                    code(() -> step.accept(answer(request.state(), false, "state", other))));
        }
        assertThrows(RuntimeException.class, () -> new ZitadelStateStep(bytes -> {
            throw new IllegalStateException("no random");
        }).prepare(REQUEST));
    }

    @Test
    void pKCEStep() {
        var step = new ZitadelPkceStep(ZitadelRandom.secure());
        var request = step.prepare(REQUEST);
        assertEquals(Bytes.sha256Url(request.verifier()), request.params().get("code_challenge"));
        assertEquals("S256", request.params().get("code_challenge_method"));
        assertEquals(ZitadelErrorCode.CALLBACK_INVALID, code(() -> step.accept(answer(null, false))));
    }

    @Test
    void issuerStep() {
        var step = new ZitadelIssuerStep();
        step.accept(answer(null, true, "iss", "i"));
        step.accept(answer(null, false));
        assertEquals(ZitadelErrorCode.ISSUER_MISMATCH, code(() -> step.accept(answer(null, true))));
        assertEquals(ZitadelErrorCode.ISSUER_MISMATCH, code(() -> step.accept(answer(null, false, "iss", "j"))));
    }

    @Test
    void resourceAndAssuranceSteps() {
        var resources = new ZitadelResourceStep(java.util.List.of(ZitadelResourceUrl.of("https://a"),
                ZitadelResourceUrl.of("https://b"))).prepare(REQUEST);
        assertEquals(2, resources.params().all("resource").size());
        var assured = new ZitadelAssuranceStep(new ZitadelAssurance(true, 3600L, null), java.util.List.of("mfa"))
                .prepare(REQUEST);
        assertEquals("3600", assured.params().get("max_age"));
        assertEquals("mfa", assured.params().get("acr_values"));
    }

    @Test
    void assuranceMet() {
        var now = Instant.ofEpochSecond(10_000);
        var assurance = new ZitadelAssurance(true, 60L, null);
        var mfa = java.util.List.of("mfa");
        assertTrue(assurance.met("mfa", null, now, now, 0, mfa));
        assertTrue(assurance.met(null, mfa, now, now, 0, mfa));
        assertFalse(assurance.met("pwd", null, now, now, 0, mfa));
        assertFalse(assurance.met("mfa", null, now.minusSeconds(3600), now, 0, mfa));
        assertFalse(assurance.met("mfa", null, null, now, 0, mfa));
        assertFalse(new ZitadelAssurance(false, null, java.util.List.of("x")).met("y", null, now, now, 0, mfa));
    }

    @Test
    void assuranceHasOneJSONForm() {
        var json = Json.write(new ZitadelAssurance(true, 300L, java.util.List.of("a")).toWire());
        assertEquals("{\"mfa\":true,\"maxAgeSeconds\":300,\"acrValues\":[\"a\"]}", json);
        assertEquals(300L, ZitadelAssurance.fromWire(Json.object(json)).maxAgeSeconds());
    }

    @Test
    void refusesAMaximumAgeOf0() {
        var error = assertThrows(ZitadelAuthException.class,
                () -> new ZitadelAssuranceStep(new ZitadelAssurance(false, 0L, null), null));
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
        assertEquals("maxAgeSeconds", error.field());
    }
}
