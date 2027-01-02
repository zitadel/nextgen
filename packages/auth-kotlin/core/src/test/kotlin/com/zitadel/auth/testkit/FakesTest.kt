package com.zitadel.auth.testkit

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.auth.ZitadelAuthOptions
import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.dialect.ZitadelV4Dialect
import com.zitadel.auth.jose.ZitadelJwt
import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.session.ZitadelUserSession
import java.io.IOException
import java.time.Duration
import java.util.Locale
import kotlin.test.Test
import kotlin.test.assertContentEquals
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull

class FakesTest {
    private val clock = ZitadelFixedClock(1_800_000_000L)
    private val issuer = ZitadelFakeIssuer("https://issuer.example.com", clock)
    private val auth =
        ZitadelAuth(
            ZitadelAuthConfig.builder()
                .issuer(issuer.issuer())
                .clientId("app")
                .redirectUrl("https://app.example.com/auth/callback")
                .secrets(ZitadelFakeUser.TEST_SECRET)
                .lifetime(3600, 86_400)
                .build(),
            ZitadelAuthOptions.builder().http(issuer).clock(clock).build(),
        )

    private fun sessionOf(user: ZitadelFakeUser): ZitadelUserSession =
        checkNotNull(auth.sessions().load(user.request("GET", "/x", clock)))

    private fun any(): ZitadelHttpRequest = ZitadelHttpRequest.get("https://a.example")

    @Test
    fun clockAndRandom() {
        val moved = ZitadelFixedClock(0)
        moved.advance(Duration.ofSeconds(5))
        assertEquals(5L, moved.now().epochSecond)
        val transport = ZitadelScriptedTransport()
        assertFailsWith<IOException> { transport.send(any(), Duration.ofSeconds(1)) }
        transport.answer(ZitadelHttpResponse.of(200))
        assertEquals(200, transport.send(any(), Duration.ofSeconds(1)).status)
    }

    @Test
    fun fakeUserIsInTheContextOfItsRequest() {
        val session = sessionOf(ZitadelFakeUser.named("ada").inTeam("acme").withMfa())
        assertEquals("ada", session.userId().value)
        assertEquals("acme", session.team()?.value)
        assertEquals(listOf("mfa"), session.principal(ZitadelV4Dialect()).amr)
    }

    @Test
    fun fakeUserRequest() {
        assertEquals(
            "fake-access-token",
            ZitadelFakeUser.session(clock).build().accessToken().reveal(),
        )
        val ada = ZitadelFakeUser.named("ada").withRole("admin").withScope("s")
        assertEquals("ada", sessionOf(ada.inTeam("t")).userId().value)
        val claims = ZitadelJwt.peek(issuer.token(ada.asService(), "a"))
        assertEquals("ada", claims.text("sub"))
        assertEquals("ada", claims.text("client_id"))
        assertEquals(listOf("a"), claims.texts("aud"))
        assertEquals("s", claims.text("scope"))
        assertNull(claims.get("sid"))
    }

    @Test
    fun aServiceIsAPrincipalWithoutASession() {
        val service = ZitadelFakeUser.named("job").asService()
        val principal = ZitadelV4Dialect().principal(ZitadelJwt.peek(issuer.token(service, "a")))
        assertEquals("service", principal.kind.name.lowercase(Locale.ROOT))
        assertNull(principal.claims.get("sid"))
    }

    @Test
    fun fixedClockMovesOnlyOnAdvance() {
        val moved = ZitadelFixedClock(10)
        val first = moved.now()
        moved.advance(Duration.ofSeconds(60))
        assertEquals(10L, first.epochSecond)
        assertEquals(70L, moved.now().epochSecond)
    }

    @Test
    fun fixedRandomRepeats() {
        val bytes = ByteArray(5)
        ZitadelFixedRandom(byteArrayOf(1, 2)).nextBytes(bytes)
        assertContentEquals(byteArrayOf(1, 2, 1, 2, 1), bytes)
    }

    @Test
    fun scriptedTransportFailsAsAsked() {
        val wrapped = ZitadelScriptedTransport(ZitadelHttp { _, _ -> ZitadelHttpResponse.of(200) })
        wrapped.failNext(1)
        assertFailsWith<IOException> { wrapped.send(any(), Duration.ofSeconds(1)) }
        assertEquals(200, wrapped.send(any(), Duration.ofSeconds(1)).status)
        val transport = ZitadelScriptedTransport().answer(ZitadelHttpResponse.of(204))
        assertEquals(204, transport.send(any(), Duration.ofSeconds(1)).status)
        assertFailsWith<IOException> { transport.send(any(), Duration.ofSeconds(1)) }
        assertEquals(2, transport.requests().size)
    }
}
