package com.zitadel.auth.failure;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import java.util.Map;
import com.zitadel.auth.internal.Json;
import java.util.Arrays;
import java.util.List;
import com.zitadel.auth.guard.ZitadelRefuse;

class FailureTest {
    @Test
    void errorVectors() {
        var shared = Vectors.list(Vectors.file("errors").get("codes"));
        assertEquals(shared.size(), ZitadelErrorCode.values().length);
        for (var one : com.zitadel.auth.Vectors.cases("errors", "codes")) {
            Map<String, Object> c = one.map();
            var code = Arrays.stream(ZitadelErrorCode.values()).filter(v -> v.wire().equals(c.get("code")))
                    .findFirst().orElseThrow();
            assertEquals(Vectors.number(c.get("httpStatus")), code.httpStatus(), code.wire());
            assertEquals(c.get("temporary"), code.temporary(), code.wire());
            var guard = Vectors.map(c.get("guard"));
            var refused = ZitadelRefuse.from(new ZitadelAuthException(code), false);
            assertEquals(Vectors.number(guard.get("status")), refused.status(), code.wire());
            var retry = refused.toResponse().header("retry-after");
            assertEquals(guard.get("retryAfterSeconds") == null ? null : String.valueOf(
                    Vectors.number(guard.get("retryAfterSeconds"))), retry, code.wire());
            one.passed();
        }
    }

    @Test
    void challengeVectors() {
        var file = Vectors.file("challenge");
        for (var one : com.zitadel.auth.Vectors.cases("challenge", "build")) {
            Map<String, Object> c = one.map();
            assertEquals(c.get("header"), challenge(Vectors.map(c.get("challenge"))).toString());
            one.passed();
        }
        for (var one : com.zitadel.auth.Vectors.cases("challenge", "read")) {
            Map<String, Object> c = one.map();
            var parsed = ZitadelChallenge.parse(Json.texts(c.get("headers")).toArray(String[]::new));
            if (Boolean.TRUE.equals(c.get("found"))) {
                var want = challenge(Vectors.map(c.get("challenge")));
                assertEquals(want.error(), parsed.error());
                assertEquals(want.errorDescription(), parsed.errorDescription());
                assertEquals(want.resourceMetadata(), parsed.resourceMetadata());
                assertEquals(want.scope() == null ? List.of() : want.scope(),
                        parsed.scope() == null ? List.of() : parsed.scope());
            } else {
                assertNull(parsed);
            }
            one.passed();
        }
    }

    @Test
    void errorMatchesCodeAndCause() {
        var cause = new IllegalStateException("x");
        var error = new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, cause);
        assertTrue(ZitadelAuthException.is(new RuntimeException(error), ZitadelErrorCode.SERVER_UNAVAILABLE)
                || ZitadelAuthException.is(error, ZitadelErrorCode.SERVER_UNAVAILABLE));
        assertSame(cause, error.getCause());
        assertFalse(ZitadelAuthException.is(error, ZitadelErrorCode.TRY_AGAIN));
    }

    @Test
    void errorMessageHidesServerDescription() {
        var error = new ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED, null, null, null, "invalid_grant",
                "code abc123", null);
        assertFalse(error.getMessage().contains("abc123"), error.getMessage());
        assertFalse(error.toString().contains("abc123"), error.toString());
    }

    @Test
    void codes() {
        var want = Map.of(ZitadelErrorCode.CALLBACK_INVALID, 400, ZitadelErrorCode.TOKEN_EXPIRED, 401,
                ZitadelErrorCode.PERMISSION_MISSING, 403, ZitadelErrorCode.CONFIG_INVALID, 500,
                ZitadelErrorCode.SERVER_REFUSED, 502, ZitadelErrorCode.TRY_AGAIN, 503,
                ZitadelErrorCode.STORE_UNAVAILABLE, 503);
        want.forEach((code, status) -> {
            assertEquals(status, code.httpStatus(), code.wire());
            assertEquals(status == 503, new ZitadelAuthException(code).temporary(), code.wire());
        });
    }

    @Test
    void codeOf() {
        assertEquals(ZitadelErrorCode.LOGIN_REFUSED, new ZitadelAuthException(ZitadelErrorCode.LOGIN_REFUSED).code());
        assertFalse(ZitadelAuthException.is(new IllegalStateException("x"), ZitadelErrorCode.LOGIN_REFUSED));
    }

    @Test
    void problemWrite() {
        var response = new ZitadelProblem(null, "Closed", 409, null, null, Map.of("status", 200, "order", "1"))
                .toResponse();
        assertEquals(409, response.status());
        assertEquals("application/problem+json", response.header("content-type"));
        var body = Json.object(response.text());
        assertEquals(409L, Vectors.number(body.get("status")));
        assertEquals("1", body.get("order"));
        assertEquals("Closed", body.get("title"));
    }

    @Test
    void challengeRoundTrip() {
        var in = ZitadelChallenge.builder().error("insufficient_user_authentication").errorDescription("say \"hi\"")
                .scope(List.of("a", "b")).acrValues(List.of("mfa")).maxAgeSeconds(300L)
                .resourceMetadata("https://x/.well-known/oauth-protected-resource").build();
        var out = ZitadelChallenge.parse("Basic x", in.toString());
        assertEquals(in.error(), out.error());
        assertEquals(in.errorDescription(), out.errorDescription());
        assertEquals(in.scope(), out.scope());
        assertEquals(300L, out.maxAgeSeconds());
        assertEquals(in.resourceMetadata(), out.resourceMetadata());
    }

    @Test
    void challengeCannotInjectHeaderLines() {
        var got = ZitadelChallenge.builder().realm("a\r\nX: y").build().toString();
        assertFalse(got.contains("\r") || got.contains("\n"), got);
    }

    @Test
    void parseChallengeWithoutBearer() {
        assertNull(ZitadelChallenge.parse("Basic realm=\"x\""));
    }

    @Test
    void aDPoPChallengeNamesTheAlgorithms() {
        var challenge = ZitadelChallenge.builder().scheme("DPoP").error("use_dpop_nonce")
                .algs(List.of("ES256", "EdDSA")).build();
        var want = "DPoP error=\"use_dpop_nonce\", algs=\"ES256 EdDSA\"";
        assertEquals(want, challenge.toString());
        assertEquals(want, ZitadelChallenge.parse(want).toString());
    }

    private static ZitadelChallenge challenge(java.util.Map<String, Object> fields) {
        var builder = ZitadelChallenge.builder().error(Vectors.text(fields.get("error")))
                .errorDescription(Vectors.text(fields.get("errorDescription")))
                .resourceMetadata(Vectors.text(fields.get("resourceMetadata")));
        if (fields.get("scope") != null) {
            builder.scope(Json.texts(fields.get("scope")));
        }
        if (fields.get("acrValues") != null) {
            builder.acrValues(Json.texts(fields.get("acrValues")));
        }
        if (fields.get("maxAgeSeconds") != null) {
            builder.maxAgeSeconds(Vectors.number(fields.get("maxAgeSeconds")));
        }
        return builder.build();
    }
}
