package com.zitadel.auth.middleware

import com.zitadel.auth.config.ZitadelLifetime
import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.credential.ZitadelRefreshToken
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.grant.ZitadelTokenSet
import com.zitadel.auth.logout.ZitadelLogoutReceiver
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.session.ZitadelCookieSession
import com.zitadel.auth.session.ZitadelSessions
import com.zitadel.auth.session.ZitadelUserSession
import java.time.Instant
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull
import kotlin.test.assertTrue
import org.junit.jupiter.api.Nested

private const val APP = "https://app.example.com"

private class FixedClock(epochSecond: Long) : ZitadelClock {
    private val instant: Instant = Instant.ofEpochSecond(epochSecond)

    override fun now(): Instant = instant
}

class ZitadelSessionMiddlewareTest {
    private val clock = FixedClock(1_800_000_000L)
    private val sealer = ZitadelSealer(listOf(ZitadelSecret.of("0123456789abcdef0123456789abcdef")))
    private val sessions =
        ZitadelSessions(
            ZitadelCookieSession(sealer, ZitadelLifetime(3600L, 86400L), clock, true),
            null,
            clock,
            null,
            null,
            10L,
        )
    private val middleware = ZitadelSessionMiddleware(sessions, null)

    private fun signedInSession(): ZitadelUserSession =
        ZitadelUserSession.builder()
            .id("session-1")
            .userId("user-1")
            .tokens(
                ZitadelTokenSet(
                    ZitadelAccessToken.of("fake-access-token"),
                    clock.now().plusSeconds(3600),
                    ZitadelRefreshToken.of("r"),
                    null,
                    null,
                ),
            )
            .createdAt(clock.now())
            .lastUsed(clock.now())
            .clock(clock)
            .build()

    private fun cookie(): String = sessions.save(signedInSession()).first().split(";", limit = 2)[0]

    @Nested
    inner class RouteConfiguration {
        @Test
        fun refusesAReceiver() {
            val flaws =
                listOf(
                    Triple("without a handler", "a", true),
                    Triple("at a path that is not below the base", "/a", false),
                    Triple("at a pattern", "{x}", false),
                )
            for ((flaw, path, withoutHandler) in flaws) {
                val receiver: ZitadelLogoutReceiver? =
                    if (withoutHandler) null
                    else ZitadelLogoutReceiver { ZitadelHttpResponse.of(200) }
                val error =
                    assertFailsWith<ZitadelAuthException> {
                        ZitadelRouteHandler.checkReceivers(mapOf(path to receiver))
                    }
                assertTrue(checkNotNull(error.message).contains("logoutReceivers"), flaw)
            }
        }
    }

    @Nested
    inner class SessionMiddleware {
        @Test
        fun handsTheSessionAndTheCallerToTheHandler() {
            for (signedIn in listOf(false, true)) {
                val request = ZitadelHttpRequest.get("$APP/")
                val opened =
                    middleware.open(
                        if (signedIn) request.withHeader("cookie", cookie()) else request,
                    )
                assertNull(opened.response)
                assertEquals(if (signedIn) "user-1" else null, opened.session?.userId()?.value)
            }
        }

        @Test
        fun aChangeFromAnotherSiteGetsNoSessionNoUserAndNoCookie() {
            val request =
                ZitadelHttpRequest.of("POST", "$APP/")
                    .withHeader("cookie", cookie())
                    .withHeader("sec-fetch-site", "cross-site")
            val opened = middleware.open(request)
            assertNull(opened.response)
            assertNull(opened.session)
            assertNull(opened.principal)
            assertTrue(opened.cookies.isEmpty())
        }

        @Test
        fun aCookieOfTheHandlerWins() {
            val response = ZitadelHttpResponse.of(200).addHeader("set-cookie", "a=handler; Path=/")
            val out =
                ZitadelSessionMiddleware.withSessionCookies(
                    response,
                    listOf("a=session", "b=session"),
                )
            assertEquals(listOf("a=handler; Path=/", "b=session"), out.headerValues("set-cookie"))
        }
    }
}
