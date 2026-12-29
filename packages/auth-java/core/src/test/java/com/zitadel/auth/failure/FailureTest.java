package com.zitadel.auth.failure;

import static org.junit.jupiter.api.Assertions.*;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import java.time.Duration;
import java.util.Map;
import com.zitadel.auth.internal.Json;
import java.util.Arrays;
import java.util.List;
import com.zitadel.auth.guard.ZitadelRefuse;

class FailureTest {
    private static final String ERRORS_CODES =
            "[{\"code\":\"assurance_required\",\"temporary\":false,\"httpStatus\":401,\"meaning\":\"The login is " +
            "too weak or too old for the rule (RFC 9470). The rule needs mfa, an acr value, or a login that is ne" +
            "wer than maxAgeSeconds. For mfa, the acr of the login must be one of mfaAcrValues, or the amr claim " +
            "must contain mfa (RFC 8176)\",\"guard\":{\"status\":401,\"challenge\":\"insufficient_user_authentica" +
            "tion\"}},{\"code\":\"callback_invalid\",\"temporary\":false,\"httpStatus\":400,\"meaning\":\"The log" +
            "in answer does not match a login attempt: unknown or used state, an attempt older than 10 minutes, o" +
            "r no code\",\"guard\":{\"status\":400}},{\"code\":\"config_invalid\",\"temporary\":false,\"httpStatu" +
            "s\":500,\"meaning\":\"A setting or a part is wrong or missing, or a question about an object has no " +
            "decider. field names the value\",\"guard\":{\"status\":500}},{\"code\":\"credential_failed\",\"tempo" +
            "rary\":true,\"httpStatus\":503,\"meaning\":\"A signer or a key service of the application failed, so" +
            " the library cannot prove the identity of the application\",\"guard\":{\"status\":503,\"retryAfterSe" +
            "conds\":5}},{\"code\":\"issuer_mismatch\",\"temporary\":false,\"httpStatus\":400,\"meaning\":\"The m" +
            "etadata or the login answer names another issuer (RFC 9207)\",\"guard\":{\"status\":400}},{\"code\":" +
            "\"issuer_not_allowed\",\"temporary\":false,\"httpStatus\":500,\"meaning\":\"An MCP server names a lo" +
            "gin server that the application does not accept\",\"guard\":{\"status\":500}},{\"code\":\"login_refu" +
            "sed\",\"temporary\":false,\"httpStatus\":403,\"meaning\":\"ZITADEL refused the login, such as with a" +
            "ccess_denied or invalid_scope, or the login hook refused it\",\"guard\":{\"status\":403}},{\"code\":" +
            "\"login_required\",\"temporary\":false,\"httpStatus\":401,\"meaning\":\"There is no session, or it e" +
            "nded. loginUrl starts a new login\",\"guard\":{\"status\":401}},{\"code\":\"permission_missing\",\"t" +
            "emporary\":false,\"httpStatus\":403,\"meaning\":\"The caller lacks a scope, a role or a team, the ca" +
            "ller is of the wrong kind, or the decider said no\",\"guard\":{\"status\":403,\"challenge\":\"insuff" +
            "icient_scope\"}},{\"code\":\"proof_invalid\",\"temporary\":false,\"httpStatus\":401,\"meaning\":\"A " +
            "DPoP proof or an HTTP signature does not match the token or the request\",\"guard\":{\"status\":401}" +
            "},{\"code\":\"proof_limit_reached\",\"temporary\":true,\"httpStatus\":429,\"meaning\":\"One user and " +
            "client hold too many unexpired proofs\",\"guard\":{\"status\":429,\"retryAfterSeconds\":5}" +
            "},{\"code\":\"proof_repeated\",\"temporary\":false,\"httpStatus\":401,\"meaning\":\"A proof or a mes" +
            "sage was already used\",\"guard\":{\"status\":401}},{\"code\":\"renewal_refused\",\"temporary\":fals" +
            "e,\"httpStatus\":500,\"meaning\":\"ZITADEL refused the renewal of a session. ZITADEL v4 sends invali" +
            "d_request for this, and the library treats it like invalid_grant\",\"guard\":{\"status\":500}},{\"co" +
            "de\":\"server_refused\",\"temporary\":false,\"httpStatus\":502,\"meaning\":\"The server refused a st" +
            "andard that the application uses, such as PAR or a client credential, or its metadata lacks a requir" +
            "ed address. The library never retries with less security\",\"guard\":{\"status\":502}},{\"code\":\"s" +
            "erver_unavailable\",\"temporary\":true,\"httpStatus\":503,\"meaning\":\"The server did not answer in" +
            " time, the network failed, or the server answered 429 or 5xx\",\"guard\":{\"status\":503,\"retryAfte" +
            "rSeconds\":5}},{\"code\":\"session_too_large\",\"temporary\":false,\"httpStatus\":500,\"meaning\":\"" +
            "The sealed session is larger than a browser accepts in a cookie. The application must keep the sessi" +
            "on in a store with ZitadelStoredSession\",\"guard\":{\"status\":500}},{\"code\":\"store_unavailable" +
            "\",\"temporary\":true,\"httpStatus\":503,\"meaning\":\"The session store, the cache or the locker fa" +
            "iled\",\"guard\":{\"status\":503,\"retryAfterSeconds\":5}},{\"code\":\"token_expired\",\"temporary\"" +
            ":false,\"httpStatus\":401,\"meaning\":\"The token is no longer valid in time, also after leeway\",\"" +
            "guard\":{\"status\":401,\"challenge\":\"invalid_token\"}},{\"code\":\"token_invalid\",\"temporary\":" +
            "false,\"httpStatus\":401,\"meaning\":\"The signature, the issuer, the audience, the kind or the algo" +
            "rithm of the token is wrong, or the token cannot be opened\",\"guard\":{\"status\":401,\"challenge\"" +
            ":\"invalid_token\"}},{\"code\":\"try_again\",\"temporary\":true,\"httpStatus\":503,\"meaning\":\"Ano" +
            "ther worker renews the same session at this moment, or the rule of FR-028 applies after a refused re" +
            "newal. The same request can work a moment later\",\"guard\":{\"status\":503,\"retryAfterSeconds\":5}" +
            "},{\"code\":\"webhook_invalid\",\"temporary\":false,\"httpStatus\":401,\"meaning\":\"The signature o" +
            "r the time of a webhook from ZITADEL is wrong\",\"guard\":{\"status\":401}}]";

    private static final String CHALLENGE_BUILD =
            "[{\"challenge\":{},\"header\":\"Bearer\"},{\"challenge\":{\"error\":\"insufficient_scope\",\"scope\"" +
            ":[\"a\",\"b\"],\"resourceMetadata\":\"https://api.example.com/.well-known/oauth-protected-resource\"" +
            "},\"header\":\"Bearer error=\\\"insufficient_scope\\\", scope=\\\"a b\\\", resource_metadata=\\\"htt" +
            "ps://api.example.com/.well-known/oauth-protected-resource\\\"\"},{\"challenge\":{\"error\":\"insuffi" +
            "cient_user_authentication\",\"acrValues\":[\"mfa\"],\"maxAgeSeconds\":300},\"header\":\"Bearer error" +
            "=\\\"insufficient_user_authentication\\\", acr_values=\\\"mfa\\\", max_age=300\"}]";

    private static final String CHALLENGE_READ =
            "[{\"headers\":[\"Bearer\"],\"found\":true,\"challenge\":{}},{\"headers\":[\"Basic realm=\\\"x\\\"\"]" +
            ",\"found\":false},{\"headers\":[\"bearer error=\\\"invalid_token\\\", error_description=\\\"a \\\\\\" +
            "\"quoted\\\\\\\", text\\\"\"],\"found\":true,\"challenge\":{\"error\":\"invalid_token\",\"errorDescr" +
            "iption\":\"a \\\"quoted\\\", text\"}},{\"headers\":[\"Basic x\",\"Bearer scope=\\\"a b\\\", resource" +
            "_metadata=\\\"https://m.example.com/x\\\", max_age=\\\"0\\\"\"],\"found\":true,\"challenge\":{\"scop" +
            "e\":[\"a\",\"b\"],\"resourceMetadata\":\"https://m.example.com/x\",\"maxAgeSeconds\":0}},{\"headers" +
            "\":[\"DPoP error=\\\"use_dpop_nonce\\\"\"],\"found\":true,\"challenge\":{\"error\":\"use_dpop_nonce" +
            "\"}}]";

    @Test
    void errorCodeCases() {
        var shared = Json.list(Json.parse(ERRORS_CODES));
        assertEquals(shared.size(), ZitadelErrorCode.values().length);
        for (var one : Json.list(Json.parse(ERRORS_CODES))) {
            Map<String, Object> c = Json.map(one);
            var code = Arrays.stream(ZitadelErrorCode.values()).filter(v -> v.wire().equals(c.get("code")))
                    .findFirst().orElseThrow();
            assertEquals(((Number) c.get("httpStatus")).longValue(), code.httpStatus(), code.wire());
            assertEquals(c.get("temporary"), code.temporary(), code.wire());
            var guard = Json.map(c.get("guard"));
            var refused = ZitadelRefuse.from(new ZitadelAuthException(code), false);
            assertEquals(((Number) guard.get("status")).longValue(), refused.status(), code.wire());
            var retry = refused.toResponse().header("retry-after");
            assertEquals(guard.get("retryAfterSeconds") == null ? null : String.valueOf(
                    ((Number) guard.get("retryAfterSeconds")).longValue()), retry, code.wire());
        }
    }

    @Test
    void challengeCases() {
        for (var one : Json.list(Json.parse(CHALLENGE_BUILD))) {
            Map<String, Object> c = Json.map(one);
            assertEquals(c.get("header"), challenge(Json.map(c.get("challenge"))).toString());
        }
        for (var one : Json.list(Json.parse(CHALLENGE_READ))) {
            Map<String, Object> c = Json.map(one);
            var parsed = ZitadelChallenge.parse(Json.texts(c.get("headers")).toArray(String[]::new));
            if (Boolean.TRUE.equals(c.get("found"))) {
                var want = challenge(Json.map(c.get("challenge")));
                assertEquals(want.error(), parsed.error());
                assertEquals(want.errorDescription(), parsed.errorDescription());
                assertEquals(want.resourceMetadata(), parsed.resourceMetadata());
                assertEquals(want.scope() == null ? List.of() : want.scope(),
                        parsed.scope() == null ? List.of() : parsed.scope());
            } else {
                assertNull(parsed);
            }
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
        assertEquals(409L, ((Number) body.get("status")).longValue());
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
        var builder = ZitadelChallenge.builder().error(Json.text(fields.get("error")))
                .errorDescription(Json.text(fields.get("errorDescription")))
                .resourceMetadata(Json.text(fields.get("resourceMetadata")));
        if (fields.get("scope") != null) {
            builder.scope(Json.texts(fields.get("scope")));
        }
        if (fields.get("acrValues") != null) {
            builder.acrValues(Json.texts(fields.get("acrValues")));
        }
        if (fields.get("maxAgeSeconds") != null) {
            builder.maxAgeSeconds(((Number) fields.get("maxAgeSeconds")).longValue());
        }
        return builder.build();
    }

    @ParameterizedTest
    @ValueSource(ints = {200, 600})
    void refusesAStatusOutsideTheErrorRange(int status) {
        var error = assertThrows(ZitadelAuthException.class, () -> new ZitadelProblem("x", status));
        assertEquals("status", error.field());
    }

    @Test
    void readsARunOfDashesQuickly() {
        var header = "Bearer " + "-".repeat(200_000);
        assertTimeout(Duration.ofSeconds(1), () -> {
            var challenge = ZitadelChallenge.parse(header);
            assertTrue(challenge == null || challenge.error() == null);
        });
    }

    @Test
    void readsQuotedValuesThatNeverEndQuickly() {
        var header = "Bearer " + "a=\"\\".repeat(50_000);
        assertTimeout(Duration.ofSeconds(1), () -> {
            var challenge = ZitadelChallenge.parse(header);
            assertTrue(challenge == null || challenge.error() == null);
        });
    }
}
