package com.zitadel.auth.guard

import com.zitadel.auth.dialect.ZitadelExpectation
import com.zitadel.auth.dialect.ZitadelPrincipalKind
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelChallenge
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.identifier.ZitadelIssuer
import com.zitadel.auth.port.ZitadelHttpRequest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertIs
import kotlin.test.assertNull
import kotlin.test.assertTrue

private const val URL = "https://app.example.com/"

private fun authorized(header: String, url: String): ZitadelHttpRequest =
    ZitadelHttpRequest.get(url).withHeader("authorization", header)

private fun refuse(status: Int): ZitadelRefuse =
    ZitadelRefuse.of(status, ZitadelErrorCode.PERMISSION_MISSING)

private fun nothing(): ZitadelGuardParts =
    ZitadelGuardParts(null, null, null, null, null, null, 0L, null, null, null, null)

class GuardTest {
    @Test
    fun results() {
        val cases = listOf(Triple(403, false, 403), Triple(200, false, 500), Triple(503, true, 503))
        for ((status, problemDetails, written) in cases) {
            val result =
                ZitadelRefuse.of(
                    status,
                    ZitadelErrorCode.TRY_AGAIN,
                    emptyList(),
                    mapOf("x-a" to "b"),
                    problemDetails,
                    null,
                )
            val response = result.toResponse()
            assertEquals(written, response.status)
            assertEquals("b", response.header("x-a"))
            assertEquals(problemDetails, response.body.isNotEmpty())
        }
    }

    @Test
    fun bearerToken() {
        assertEquals("abc", ZitadelGuards.bearerToken(authorized("bearer abc", URL))?.reveal())
        assertNull(ZitadelGuards.bearerToken(authorized("Basic abc", URL)))
        val bad =
            listOf(
                authorized("Bearer", URL),
                authorized("Bearer a b", URL),
                authorized("Bearer a,b", URL),
                authorized("Bearer abc", "$URL?access_token=x"),
            )
        for (request in bad) {
            val refused =
                assertFailsWith<ZitadelAuthException> { ZitadelGuards.bearerToken(request) }
            assertEquals(ZitadelErrorCode.TOKEN_INVALID, refused.code())
        }
    }

    @Test
    fun rejectConfiguration() {
        val parts = nothing()
        val issuer = ZitadelIssuer.of("https://i.example")
        val empty = ZitadelRejectOptions(emptyList(), null, null, null, false)
        assertFailsWith<ZitadelAuthException> { ZitadelRejectGuard(parts, empty) }
        val services =
            ZitadelRejectOptions(listOf(ZitadelPrincipalKind.SERVICE), null, null, null, false)
        assertFailsWith<ZitadelAuthException> { ZitadelRejectGuard(parts, services) }
        assertFailsWith<ZitadelAuthException> { ZitadelExpectation(issuer, emptyList(), null) }
        val refused =
            assertIs<ZitadelRefuse>(
                ZitadelRejectGuard(parts, null).decide(ZitadelHttpRequest.get(URL)),
            )
        assertEquals(401, refused.status)
        assertTrue(refused.toResponse().header("www-authenticate").orEmpty().startsWith("Bearer"))
    }

    @Test
    fun aRefusalHasNoBodyWithoutProblemDetails() {
        val response = refuse(403).toResponse()
        assertEquals(403, response.status)
        assertEquals("", response.text())
    }

    @Test
    fun aBearerTokenIsNotADPoPToken() {
        assertNull(ZitadelGuards.bearerToken(authorized("DPoP at", URL)))
    }

    @Test
    fun aResultThatPassesCanAddHeaders() {
        val adding = ZitadelGuard { _, _ -> ZitadelProceed(null, null, mapOf("dpop-nonce" to "n")) }
        val result =
            assertIs<ZitadelProceed>(ZitadelAllGuards(adding).decide(ZitadelHttpRequest.get(URL)))
        assertEquals("n", result.headers["dpop-nonce"])
        val refused =
            ZitadelRefuse.of(
                401,
                ZitadelErrorCode.LOGIN_REQUIRED,
                listOf(
                    ZitadelChallenge.builder().build(),
                    ZitadelChallenge.builder().scheme("DPoP").build(),
                ),
                emptyMap(),
                false,
                null,
            )
        assertEquals("Bearer, DPoP", refused.toResponse().header("www-authenticate"))
    }

    @Test
    fun cookiesAreSecureExceptOnTheOwnMachine() {
        val cases =
            listOf(
                "app.example.com" to true,
                "localhost.evil.example" to true,
                "10.0.0.2:8080" to true,
                "localhost:3000" to false,
                "127.0.0.1" to false,
                "[::1]:8080" to false,
                "app.localhost" to true,
                "127.0.0.2" to true,
            )
        for ((host, secure) in cases) {
            val request = ZitadelHttpRequest.get("http://$host/")
            assertEquals(
                listOf(if (secure) "a=1; Path=/; Secure" else "a=1; Path=/"),
                ZitadelGuardContext.secured(request, listOf("a=1; Path=/")),
            )
        }
        assertEquals(
            listOf("a=1; secure"),
            ZitadelGuardContext.secured(ZitadelHttpRequest.get(URL), listOf("a=1; secure")),
        )
    }
}
