package com.zitadel.auth.failure

import com.zitadel.auth.guard.ZitadelRefuse
import com.zitadel.auth.internal.Json
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertSame
import kotlin.test.assertTrue

class FailureTest {
    private data class ErrorRow(
        val wire: String,
        val temporary: Boolean,
        val httpStatus: Int,
        val guardStatus: Int,
        val retryAfterSeconds: Long?,
    )

    private data class ReadRow(val headers: List<String>, val want: ZitadelChallenge?)

    private val errorRows =
        listOf(
            ErrorRow("assurance_required", false, 401, 401, null),
            ErrorRow("callback_invalid", false, 400, 400, null),
            ErrorRow("config_invalid", false, 500, 500, null),
            ErrorRow("credential_failed", true, 503, 503, 5L),
            ErrorRow("issuer_mismatch", false, 400, 400, null),
            ErrorRow("issuer_not_allowed", false, 500, 500, null),
            ErrorRow("login_refused", false, 403, 403, null),
            ErrorRow("login_required", false, 401, 401, null),
            ErrorRow("permission_missing", false, 403, 403, null),
            ErrorRow("proof_invalid", false, 401, 401, null),
            ErrorRow("proof_limit_reached", true, 429, 429, 5L),
            ErrorRow("proof_repeated", false, 401, 401, null),
            ErrorRow("renewal_refused", false, 500, 500, null),
            ErrorRow("server_refused", false, 502, 502, null),
            ErrorRow("server_unavailable", true, 503, 503, 5L),
            ErrorRow("session_too_large", false, 500, 500, null),
            ErrorRow("store_unavailable", true, 503, 503, 5L),
            ErrorRow("token_expired", false, 401, 401, null),
            ErrorRow("token_invalid", false, 401, 401, null),
            ErrorRow("try_again", true, 503, 503, 5L),
            ErrorRow("webhook_invalid", false, 401, 401, null),
        )

    @Test
    fun errorCodeCases() {
        assertEquals(errorRows.size, ZitadelErrorCode.entries.size)
        for (row in errorRows) {
            val code = ZitadelErrorCode.entries.first { it.wire() == row.wire }
            assertEquals(row.httpStatus, code.httpStatus(), code.wire())
            assertEquals(row.temporary, code.temporary(), code.wire())
            val refused = ZitadelRefuse.from(ZitadelAuthException(code), false)
            assertEquals(row.guardStatus, refused.status, code.wire())
            assertEquals(
                row.retryAfterSeconds?.toString(),
                refused.toResponse().header("retry-after"),
                code.wire(),
            )
        }
    }

    @Test
    fun challengeCases() {
        val withScope =
            ZitadelChallenge.builder()
                .error("insufficient_scope")
                .scope(listOf("a", "b"))
                .resourceMetadata("https://api.example.com/.well-known/oauth-protected-resource")
                .build()
        assertEquals("Bearer", ZitadelChallenge.builder().build().toString())
        assertEquals(
            "Bearer error=\"insufficient_scope\", scope=\"a b\", " +
                "resource_metadata=\"https://api.example.com/.well-known/oauth-protected-resource\"",
            withScope.toString(),
        )
        val withAcr =
            ZitadelChallenge.builder()
                .error("insufficient_user_authentication")
                .acrValues(listOf("mfa"))
                .maxAgeSeconds(300L)
                .build()
        assertEquals(
            "Bearer error=\"insufficient_user_authentication\", acr_values=\"mfa\", max_age=300",
            withAcr.toString(),
        )
        assertReadCases()
    }

    private fun assertReadCases() {
        val rows =
            listOf(
                ReadRow(listOf("Bearer"), ZitadelChallenge.builder().build()),
                ReadRow(listOf("Basic realm=\"x\""), null),
                ReadRow(
                    listOf(
                        "bearer error=\"invalid_token\", error_description=\"a \\\"quoted\\\", text\"",
                    ),
                    ZitadelChallenge.builder()
                        .error("invalid_token")
                        .errorDescription("a \"quoted\", text")
                        .build(),
                ),
                ReadRow(
                    listOf(
                        "Basic x",
                        "Bearer scope=\"a b\", resource_metadata=\"https://m.example.com/x\", max_age=\"0\"",
                    ),
                    ZitadelChallenge.builder()
                        .scope(listOf("a", "b"))
                        .resourceMetadata("https://m.example.com/x")
                        .maxAgeSeconds(0L)
                        .build(),
                ),
                ReadRow(
                    listOf("DPoP error=\"use_dpop_nonce\""),
                    ZitadelChallenge.builder().error("use_dpop_nonce").build(),
                ),
            )
        for (row in rows) {
            val parsed = ZitadelChallenge.parse(*row.headers.toTypedArray())
            val want = row.want
            if (want == null) {
                assertNull(parsed)
                continue
            }
            val found = assertNotNull(parsed)
            assertEquals(want.error, found.error)
            assertEquals(want.errorDescription, found.errorDescription)
            assertEquals(want.resourceMetadata, found.resourceMetadata)
            assertEquals(want.scope ?: emptyList(), found.scope ?: emptyList())
        }
    }

    @Test
    fun errorMatchesCodeAndCause() {
        val cause = IllegalStateException("x")
        val error = ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, cause)
        assertTrue(
            ZitadelAuthException.`is`(
                RuntimeException(error),
                ZitadelErrorCode.SERVER_UNAVAILABLE,
            ) || ZitadelAuthException.`is`(error, ZitadelErrorCode.SERVER_UNAVAILABLE),
        )
        assertSame(cause, error.cause)
        assertFalse(ZitadelAuthException.`is`(error, ZitadelErrorCode.TRY_AGAIN))
    }

    @Test
    fun errorMessageHidesServerDescription() {
        val error =
            ZitadelAuthException(
                ZitadelErrorCode.SERVER_REFUSED,
                null,
                null,
                null,
                "invalid_grant",
                "code abc123",
                null,
            )
        assertFalse(error.message.orEmpty().contains("abc123"), error.message)
        assertFalse(error.toString().contains("abc123"), error.toString())
    }

    @Test
    fun codes() {
        val want =
            mapOf(
                ZitadelErrorCode.CALLBACK_INVALID to 400,
                ZitadelErrorCode.TOKEN_EXPIRED to 401,
                ZitadelErrorCode.PERMISSION_MISSING to 403,
                ZitadelErrorCode.CONFIG_INVALID to 500,
                ZitadelErrorCode.SERVER_REFUSED to 502,
                ZitadelErrorCode.TRY_AGAIN to 503,
                ZitadelErrorCode.STORE_UNAVAILABLE to 503,
            )
        want.forEach { (code, status) ->
            assertEquals(status, code.httpStatus(), code.wire())
            assertEquals(status == 503, ZitadelAuthException(code).temporary(), code.wire())
        }
    }

    @Test
    fun codeOf() {
        assertEquals(
            ZitadelErrorCode.LOGIN_REFUSED,
            ZitadelAuthException(ZitadelErrorCode.LOGIN_REFUSED).code(),
        )
        assertFalse(
            ZitadelAuthException.`is`(IllegalStateException("x"), ZitadelErrorCode.LOGIN_REFUSED),
        )
    }

    @Test
    fun problemWrite() {
        val response =
            ZitadelProblem(null, "Closed", 409, null, null, mapOf("status" to 200, "order" to "1"))
                .toResponse()
        assertEquals(409, response.status)
        assertEquals("application/problem+json", response.header("content-type"))
        val body = Json.`object`(response.text())
        assertEquals(409L, body["status"])
        assertEquals("1", body["order"])
        assertEquals("Closed", body["title"])
    }

    @Test
    fun challengeRoundTrip() {
        val input =
            ZitadelChallenge.builder()
                .error("insufficient_user_authentication")
                .errorDescription("say \"hi\"")
                .scope(listOf("a", "b"))
                .acrValues(listOf("mfa"))
                .maxAgeSeconds(300L)
                .resourceMetadata("https://x/.well-known/oauth-protected-resource")
                .build()
        val output = assertNotNull(ZitadelChallenge.parse("Basic x", input.toString()))
        assertEquals(input.error, output.error)
        assertEquals(input.errorDescription, output.errorDescription)
        assertEquals(input.scope, output.scope)
        assertEquals(300L, output.maxAgeSeconds)
        assertEquals(input.resourceMetadata, output.resourceMetadata)
    }

    @Test
    fun challengeCannotInjectHeaderLines() {
        val got = ZitadelChallenge.builder().realm("a\r\nX: y").build().toString()
        assertFalse(got.contains("\r") || got.contains("\n"), got)
    }

    @Test
    fun parseChallengeWithoutBearer() {
        assertNull(ZitadelChallenge.parse("Basic realm=\"x\""))
    }

    @Test
    fun aDPoPChallengeNamesTheAlgorithms() {
        val challenge =
            ZitadelChallenge.builder()
                .scheme("DPoP")
                .error("use_dpop_nonce")
                .algs(listOf("ES256", "EdDSA"))
                .build()
        val want = "DPoP error=\"use_dpop_nonce\", algs=\"ES256 EdDSA\""
        assertEquals(want, challenge.toString())
        assertEquals(want, ZitadelChallenge.parse(want).toString())
    }
}
