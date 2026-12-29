package com.zitadel.auth.authorize;

import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.login.ZitadelAttemptCookie;
import com.zitadel.auth.login.ZitadelLoginAttempt;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelRandom;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.time.Instant;
import static org.junit.jupiter.api.Assertions.*;
import org.junit.jupiter.api.Test;
import java.util.List;
import java.util.Map;
import com.zitadel.auth.internal.Bytes;

class AuthorizeTest {
    private static final String PKCE_CASES =
            "[{\"verifier\":\"dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk\",\"challenge\":\"E9Melhoa2OwvFrEMTJguC" +
            "HaoeK1t8URWbuGJSstw-cM\"},{\"verifier\":\"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\",\"challenge" +
            "\":\"ZtNPunH49FD35FWYhT5Tv8I7vRKQJ8uxMaL0_9eHjNA\"},{\"verifier\":\"0123456789-._~ABCDEFGHIJKLMNOPQR" +
            "STUVWXYZabcdefgh\",\"challenge\":\"i_caBufRJjOkDKFmp-Kjis2bTbI-Qv4ZqkKLiIwoPp8\"}]";

    @Test
    void givesTheChallengeOf() {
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
    void givesTheChallengeOfTheRFC() {
        var verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk";
        var bytes = java.util.Base64.getUrlDecoder().decode(verifier);
        var out = new ZitadelPkceStep(target -> System.arraycopy(bytes, 0, target, 0, target.length))
                .prepare(REQUEST);
        assertEquals(verifier, out.verifier());
        assertEquals("E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", out.params().get("code_challenge"));
        assertEquals("E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM",
                Bytes.sha256Url("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"));
    }

    @Test
    void addsANewStateAndNonceWithoutChangingTheRequest() {
        var out = new ZitadelStateStep(ZitadelRandom.secure()).prepare(REQUEST);
        assertNotNull(out.state());
        assertNotNull(out.nonce());
        assertEquals(out.state(), out.params().get("state"));
        assertNotEquals(out.state(), out.nonce());
        assertTrue(REQUEST.params().isEmpty());
    }

    @Test
    void acceptsTheStateOfTheAttempt() {
        var step = new ZitadelStateStep(ZitadelRandom.secure());
        var request = step.prepare(REQUEST);
        assertNotNull(step.accept(answer(request.state(), false, "state", request.state())));
    }

    @Test
    void refusesTheAnswer() {
        var step = new ZitadelStateStep(ZitadelRandom.secure());
        var state = step.prepare(REQUEST).state();
        for (var params : List.of(new Params(), new Params().add("state", "x"),
                new Params().add("state", state).add("state", state))) {
            var given = new ZitadelAuthorizeAnswer(params, state, null, null, "i", false);
            assertEquals(ZitadelErrorCode.CALLBACK_INVALID, code(() -> step.accept(given)));
        }
    }

    @Test
    void failsWithoutRandomBytes() {
        var error = assertThrows(IllegalStateException.class, () -> new ZitadelStateStep(bytes -> {
            throw new IllegalStateException("no random");
        }).prepare(REQUEST));
        assertEquals("no random", error.getMessage());
    }

    @Test
    void sendsTheS256ChallengeAndNeverTheVerifier() {
        var step = new ZitadelPkceStep(ZitadelRandom.secure());
        var request = step.prepare(REQUEST);
        assertEquals(Bytes.sha256Url(request.verifier()), request.params().get("code_challenge"));
        assertEquals("S256", request.params().get("code_challenge_method"));
        assertFalse(request.params().toString().contains(request.verifier()));
    }

    @Test
    void refusesAnAnswerWithoutAVerifier() {
        var given = new ZitadelAuthorizeAnswer(new Params(), null, null, "", "i", false);
        assertEquals(ZitadelErrorCode.CALLBACK_INVALID,
                code(() -> new ZitadelPkceStep(ZitadelRandom.secure()).accept(given)));
    }

    @Test
    void acceptsTheRightIssuerOrNoneIfNotAnnounced() {
        var step = new ZitadelIssuerStep();
        assertNotNull(step.accept(answer(null, true, "iss", "i")));
        assertNotNull(step.accept(answer(null, false, "iss", "i")));
        assertNotNull(step.accept(answer(null, false)));
    }

    @Test
    void refusesAnotherOrAMissingAnnouncedIssuer() {
        var step = new ZitadelIssuerStep();
        assertEquals(ZitadelErrorCode.ISSUER_MISMATCH, code(() -> step.accept(answer(null, false, "iss", "i/"))));
        assertEquals(ZitadelErrorCode.ISSUER_MISMATCH, code(() -> step.accept(answer(null, true))));
    }

    @Test
    void addTheirParameters() {
        var resources = new ZitadelResourceStep(List.of(ZitadelResourceUrl.of("https://a/1"),
                ZitadelResourceUrl.of("https://a/2"))).prepare(REQUEST);
        assertEquals(2, resources.params().all("resource").size());
        var assured = new ZitadelAssuranceStep(new ZitadelAssurance(true, 60L, null), List.of("mfa"))
                .prepare(REQUEST);
        assertEquals("max_age=60&acr_values=mfa", assured.params().toString());
    }

    @Test
    void withGives() {
        var now = Instant.ofEpochMilli(100_000);
        var mfa = List.of("mfa");
        assertTrue(ZitadelAssurance.withMfa().met(null, mfa, null, now, 0, mfa));
        var age = new ZitadelAssurance(true, 60L, null);
        assertTrue(age.met(null, mfa, now, now, 0, mfa));
        assertFalse(age.met("mfa", null, Instant.ofEpochMilli(-3_500_000), now, 0, mfa));
        assertFalse(age.met("mfa", null, null, now, 0, mfa));
        assertTrue(ZitadelAssurance.withMfa().met("mfa", null, null, now, 0, mfa));
        assertFalse(ZitadelAssurance.withMfa().met("pwd", List.of("pwd"), null, now, 0, mfa));
        var gold = new ZitadelAssurance(false, null, List.of("gold"));
        assertTrue(gold.met("gold", null, null, now, 0, mfa));
        assertFalse(gold.met(null, null, null, now, 0, mfa));
        var sixty = new ZitadelAssurance(false, 60L, null);
        assertTrue(sixty.met(null, null, Instant.ofEpochMilli(50_000), now, 0, mfa));
        var ten = new ZitadelAssurance(false, 10L, null);
        assertFalse(ten.met(null, null, Instant.ofEpochMilli(50_000), now, 0, mfa));
        assertFalse(ten.met(null, null, null, now, 0, mfa));
        assertFalse(new ZitadelAssurance(false, null, List.of("x")).met("y", null, null, now, 0, mfa));
    }

    @Test
    void writesTheSharedNames() {
        var clock = new ZitadelFixedClock(1_800_000_000L);
        var sealer = new ZitadelSealer(List.of(ZitadelSecret.of("a".repeat(32))));
        var cookie = new ZitadelAttemptCookie(sealer, clock, false);
        var assurance = new ZitadelAssurance(true, 300L, List.of("a"));
        var set = cookie.write(List.of(new ZitadelLoginAttempt("s", "n", "v", "/", 1_800_000_000L, null, assurance,
                null, null, null)));
        var value = set.substring(set.indexOf('=') + 1, set.indexOf(';'));
        assertTrue(sealer.open("attempt", value)
                .contains("\"assurance\":{\"mfa\":true,\"maxAgeSeconds\":300,\"acrValues\":[\"a\"]}"));
    }

    @Test
    void readsWhatItWrote() {
        var clock = new ZitadelFixedClock(1_800_000_000L);
        var sealer = new ZitadelSealer(List.of(ZitadelSecret.of("a".repeat(32))));
        var cookie = new ZitadelAttemptCookie(sealer, clock, false);
        var assurance = new ZitadelAssurance(true, 300L, List.of("a"));
        var set = cookie.write(List.of(new ZitadelLoginAttempt("s", "n", "v", "/", 1_800_000_000L, null, assurance,
                null, null, null)));
        var request = ZitadelHttpRequest.get("https://app.example.com/").withHeader("cookie",
                set.split(";")[0]);
        assertEquals(assurance, cookie.read(request).get(0).assurance());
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
