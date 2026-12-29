package com.zitadel.auth.testkit

import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Params
import com.zitadel.auth.jose.ZitadelJwt
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import java.io.IOException
import java.net.URI
import java.time.Duration
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNotNull
import kotlin.test.assertNull

class IssuerTest {
    private val clock = ZitadelFixedClock(1_800_000_000L)
    private val issuer = ZitadelFakeIssuer("https://issuer.example.com", clock)

    private fun send(request: ZitadelHttpRequest): ZitadelHttpResponse =
        issuer.send(request, Duration.ofSeconds(1))

    private fun post(path: String, form: Params): ZitadelHttpResponse =
        send(ZitadelHttpRequest.of("POST", issuer.issuer() + path).withBody(form.toString()))

    private fun authorize(redirect: String): ZitadelHttpResponse {
        val query =
            Params.of("client_id", issuer.clientId(), "redirect_uri", redirect, "state", "s")
        return send(ZitadelHttpRequest.get(issuer.issuer() + "/authorize?" + query))
    }

    @Test
    fun signsUserServiceAndLogoutTokens() {
        val tokens =
            mapOf(
                issuer.token(ZitadelFakeUser.named("ada"), "a") to "ada",
                issuer.serviceToken("job", "https://api.example.com") to "job",
                issuer.logoutToken("eve", "sid") to "eve",
            )
        tokens.forEach { (token, subject) ->
            val claims = ZitadelJwt.peek(token)
            assertEquals(subject, claims.text("sub"))
            assertEquals(issuer.issuer(), claims.text("iss"))
        }
        assertNull(ZitadelJwt.peek(issuer.logoutToken(null, "sid")).get("sub"))
    }

    @Test
    fun answersNothingElse() {
        assertEquals(404, send(ZitadelHttpRequest.get(issuer.issuer() + "/nothing")).status)
    }

    @Test
    fun givesAServiceTokenForTheClientCredentialsGrant() {
        val service = post("/token", Params.of("grant_type", "client_credentials"))
        assertEquals(300L, Json.`object`(service.text()).get("expires_in"))
    }

    @Test
    fun buildsTokensForTheUserThatLoggedIn() {
        issuer.logIn(ZitadelFakeUser.named("grace").withMfa())
        val login =
            Json.`object`(post("/token", Params.of("grant_type", "authorization_code")).text())
        val identity = ZitadelJwt.peek(checkNotNull(login["id_token"] as? String))
        assertEquals("grace", identity.text("sub"))
        assertEquals(listOf("mfa"), identity.texts("amr"))
    }

    @Test
    fun recordsRevokedTokens() {
        post("/revoke", Params.of("token", "one"))
        assertEquals(listOf("one"), issuer.revoked())
        assertEquals(1, issuer.requests().size)
    }

    @Test
    fun sendsABrowserBackWithACode() {
        val back =
            URI.create(checkNotNull(authorize("https://app.example.com/cb").header("location")))
        val query = Params.parse(back.rawQuery)
        assertEquals("s", query.get("state"))
        assertNotNull(query.get("code"))
    }

    @Test
    fun doesNotAcceptATokenThatItDidNotSign() {
        val nonsense = post("/introspect", Params.of("token", "nonsense"))
        assertEquals(false, Json.`object`(nonsense.text()).get("active"))
        val signed = post("/introspect", Params.of("token", issuer.sign(emptyMap())))
        assertEquals(true, Json.`object`(signed.text()).get("active"))
    }

    @Test
    fun answersThroughABrokenTransport() {
        val transport = ZitadelScriptedTransport(issuer)
        transport.failNext(1)
        val request = ZitadelHttpRequest.get(issuer.issuer() + "/.well-known/openid-configuration")
        assertFailsWith<IOException> { transport.send(request, Duration.ofSeconds(1)) }
        assertEquals(200, transport.send(request, Duration.ofSeconds(1)).status)
    }

    @Test
    fun theFakeLoginRedirectsOnlyToSafeAddresses() {
        val cases =
            listOf(
                "https://app.example.com/auth/callback" to 302,
                "http://localhost:3000/auth/callback" to 302,
                "http://evil.example.com/" to 400,
                "//evil.example.com" to 400,
                "javascript:alert(1)" to 400,
                "https://a@app.example.com/" to 400,
                "https://app.example.com/#x" to 400,
                "/relative" to 400,
            )
        cases.forEach { (redirect, status) -> assertEquals(status, authorize(redirect).status) }
    }
}
