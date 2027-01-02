package com.zitadel.auth.session

import com.zitadel.auth.config.ZitadelLifetime
import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.credential.ZitadelPublicCredential
import com.zitadel.auth.credential.ZitadelRefreshToken
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.dialect.ZitadelV4Dialect
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.grant.ZitadelTokenClient
import com.zitadel.auth.grant.ZitadelTokenRenewer
import com.zitadel.auth.grant.ZitadelTokenSet
import com.zitadel.auth.identifier.ZitadelClientId
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.identifier.ZitadelSessionId
import com.zitadel.auth.identifier.ZitadelTeamId
import com.zitadel.auth.metadata.ZitadelServerMetadata
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.port.ZitadelServices
import java.net.URI
import java.time.Duration
import java.time.Instant
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertSame
import kotlin.test.assertTrue

class SessionTest {
    private val clock = FixedClock(10_000)

    private class FixedClock(epochSecond: Long) : ZitadelClock {
        private var current: Instant = Instant.ofEpochSecond(epochSecond)

        override fun now(): Instant = current

        fun advance(by: Duration) {
            current = current.plus(by)
        }
    }

    private fun sealer(): ZitadelSealer = ZitadelSealer(listOf(ZitadelSecret.of("s".repeat(32))))

    private fun renewer(status: Int, body: String): ZitadelTokenRenewer {
        val services =
            ZitadelServices.builder()
                .http { _, _ -> ZitadelHttpResponse.json(status, body) }
                .clock(clock)
                .build()
        val metadata =
            ZitadelServerMetadata(
                "https://id",
                null,
                "https://id/token",
                null,
                null,
                null,
                null,
                null,
                false,
                false,
                null,
            )
        val client =
            ZitadelTokenClient(
                { metadata },
                ZitadelPublicCredential(ZitadelClientId.of("app")),
                services,
                ZitadelClientId.of("app"),
            )
        return ZitadelTokenRenewer(client, sealer(), services)
    }

    private fun cookies(): ZitadelCookieSession =
        ZitadelCookieSession(sealer(), LIFETIME, clock, true)

    private fun sessions(
        source: ZitadelUserSessionSource,
        renewer: ZitadelTokenRenewer?,
    ): ZitadelSessions = ZitadelSessions(source, renewer, clock, null, null, 10L)

    private fun login(fixed: FixedClock, refresh: String?): ZitadelUserSession =
        ZitadelUserSession.builder()
            .id("s1")
            .userId("ada")
            .serverSessionId("z1")
            .claims(mapOf("auth_time" to fixed.now().epochSecond))
            .tokens(
                ZitadelTokenSet(
                    ZitadelAccessToken.of("access-old"),
                    fixed.now().plusSeconds(600),
                    refresh?.let { ZitadelRefreshToken.of(it) },
                    null,
                    emptyList(),
                ),
            )
            .createdAt(fixed.now())
            .lastUsed(fixed.now())
            .clock(fixed)
            .build()

    private fun request(cookies: List<String>): ZitadelHttpRequest {
        val jar = mutableListOf<String>()
        for (cookie in cookies) {
            val pair = cookie.split(";", limit = 2)[0]
            if (!cookie.contains("Max-Age=0")) {
                jar.add(pair)
            }
        }
        val request = ZitadelHttpRequest.get("https://app.example.com/")
        return if (jar.isEmpty()) request else request.withHeader("cookie", jar.joinToString("; "))
    }

    @Test
    fun freshRenews() {
        val source = cookies()
        val before = login(clock, "refresh-old")
        val withScope =
            before
                .toBuilder()
                .tokens(
                    ZitadelTokenSet(
                        before.tokens().accessToken,
                        before.tokens().expiresAt,
                        before.tokens().refreshToken,
                        null,
                        listOf(ZitadelScope.of("orders:read")),
                    ),
                )
                .build()
        val held = source.save(withScope)
        clock.advance(Duration.ofMinutes(10))
        val opened =
            sessions(
                    source,
                    renewer(
                        200,
                        "{\"access_token\":\"access-new\",\"token_type\":\"Bearer\"," +
                            "\"expires_in\":600,\"refresh_token\":\"refresh-new\"}",
                    ),
                )
                .open(request(held))
        assertFalse(opened.cookies.isEmpty())
        val session = assertNotNull(opened.session)
        assertEquals("access-new", session.accessToken().reveal())
        assertEquals(
            listOf(ZitadelScope.of("orders:read")),
            session.tokens().scopes,
            "an answer without scope keeps the scopes",
        )
    }

    @Test
    fun refusedRenewalKeepsTheCookie() {
        val source = cookies()
        val held = source.save(login(clock, "refresh-old"))
        val opener = sessions(source, renewer(400, "{\"error\":\"invalid_request\"}"))
        data class Step(val seconds: Long, val code: ZitadelErrorCode?)
        var at = 0L
        for (step in
            listOf(
                Step(599, null),
                Step(601, ZitadelErrorCode.TRY_AGAIN),
                Step(720, ZitadelErrorCode.LOGIN_REQUIRED),
            )) {
            clock.advance(Duration.ofSeconds(step.seconds - at))
            at = step.seconds
            val opened = opener.open(request(held))
            assertTrue(opened.cookies.isEmpty(), "no cookie after a refused renewal")
            val session = assertNotNull(opened.session)
            assertTrue(opener.save(session).isEmpty())
            if (step.code == null) {
                assertEquals("access-old", session.accessToken().reveal())
            } else {
                assertEquals(
                    step.code,
                    assertFailsWith<ZitadelAuthException> { session.accessToken() }.code(),
                )
            }
        }
        val other = FixedClock(10_000)
        val last = source.save(login(other, null))
        val expired = sessions(source, null).open(request(last))
        assertNull(expired.session, "an expired login without a refresh token")
    }

    @Test
    fun refusedRenewalEndsAStoredSession() {
        val store = ZitadelMemoryStore()
        val source = ZitadelStoredSession(store, sealer(), LIFETIME, clock, true)
        val held = source.save(login(clock, "refresh-old"))
        clock.advance(Duration.ofMinutes(10))
        val opener = sessions(source, renewer(400, "{\"error\":\"invalid_grant\"}"))
        val error = assertFailsWith<ZitadelAuthException> { opener.open(request(held)) }
        assertEquals(ZitadelErrorCode.RENEWAL_REFUSED, error.code())
        assertNull(store.read(ZitadelSessionId.of("s1")), "not deleted")
    }

    @Test
    fun aTemporaryRenewalFailureDoesNotSaveTheOldTokens() {
        val source = cookies()
        val held = source.save(login(clock, "refresh-old"))
        clock.advance(Duration.ofSeconds(580))
        val opener = sessions(source, renewer(503, "{\"error\":\"temporarily_unavailable\"}"))
        val opened = opener.open(request(held))
        assertNotNull(opened.session)
        assertTrue(opened.cookies.isEmpty(), "the old tokens were saved over the store")
    }

    @Test
    fun switchTeam() {
        val to = URI.create("/auth/login?team=b")
        val switcher = ZitadelSessions(cookies(), null, clock, { _, _ -> to }, null, 10L)
        val session = login(clock, "r").toBuilder().team(ZitadelTeamId.of("a")).build()
        assertSame(session, switcher.switchTeam(session, ZitadelTeamId.of("a")))
        val error =
            assertFailsWith<ZitadelAuthException> {
                switcher.switchTeam(session, ZitadelTeamId.of("b"))
            }
        assertEquals(ZitadelErrorCode.LOGIN_REQUIRED, error.code())
        assertEquals(to, error.loginUrl())
    }

    @Test
    fun `clears the cookie of an expired session`() {
        val source = cookies()
        val held = source.save(login(clock, "refresh-old"))
        clock.advance(Duration.ofSeconds(3601))
        val opened = sessions(source, null).open(request(held))
        assertNull(opened.session)
        assertEquals(10, opened.cookies.size, "the cookie and its nine chunks")
        assertTrue(opened.cookies.all { it.contains("; Max-Age=0") }, opened.cookies.toString())
        assertTrue(opened.cookies.any { it.startsWith("__Host-zitadel-session=;") })
    }

    @Test
    fun clearsNothingWithoutASession() {
        val opened = sessions(cookies(), null).open(request(listOf("other=1")))
        assertNull(opened.session)
        assertTrue(opened.cookies.isEmpty())
    }

    @Test
    fun principalAndContext() {
        val principal = login(clock, "r").principal(ZitadelV4Dialect())
        assertEquals("user", principal.kind.wire())
        assertEquals("ada", principal.id.value)
    }

    @Test
    fun theGrantedScopesOfASessionAreThoseOfItsPrincipal() {
        val session =
            login(clock, "r")
                .toBuilder()
                .tokens(
                    ZitadelTokenSet(
                        ZitadelAccessToken.of("a"),
                        null,
                        null,
                        null,
                        listOf(ZitadelScope.of("orders:read")),
                    ),
                )
                .build()
        val principal = session.principal(ZitadelV4Dialect())
        assertTrue(principal.hasScope(ZitadelScope.of("orders:read")))
        assertFalse(principal.hasScope(ZitadelScope.of("orders:write")))
    }

    private companion object {
        val LIFETIME = ZitadelLifetime(3600, 14400)
    }
}
