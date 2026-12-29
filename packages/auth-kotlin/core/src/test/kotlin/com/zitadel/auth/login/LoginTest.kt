package com.zitadel.auth.login

import com.zitadel.auth.authorize.ZitadelAssurance
import com.zitadel.auth.authorize.ZitadelAuthorizeRequest
import com.zitadel.auth.authorize.ZitadelAuthorizeStep
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.identifier.ZitadelProjectId
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelTeamId
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Params
import com.zitadel.auth.port.ZitadelHttpRequest
import java.net.URI
import java.net.http.HttpClient
import java.net.http.HttpRequest
import java.net.http.HttpResponse
import java.time.Duration
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertSame
import kotlin.test.assertTrue

private fun code(run: () -> Unit): ZitadelErrorCode =
    assertFailsWith<ZitadelAuthException> { run() }.code()

private fun cookieOf(cookies: List<String>): String = cookies[0].split(";")[0]

class LoginTest {
    @Test
    fun login() {
        val f = AuthFixture()
        val begun =
            f.begin(
                ZitadelLoginStartOptions.builder().returnTo("/orders").loginHint("a@b.c").build(),
            )
        val params = begun.params
        assertEquals("code", params.get("response_type"))
        assertEquals("S256", params.get("code_challenge_method"))
        assertTrue(
            params.get("scope").orEmpty().startsWith("openid offline_access"),
            params.get("scope"),
        )
        assertEquals("a@b.c", params.get("login_hint"))
        assertTrue(begun.cookie.startsWith("__Host-zitadel-attempt="))
        assertFalse(begun.cookie.contains(params.get("state").orEmpty()))
        val result = f.login.finish(begun.answer())
        assertEquals("/orders", result.returnTo)
        assertEquals("user-1", result.session.userId().value)
        assertTrue(result.cookies.any { it.startsWith("__Host-zitadel-session=") })
        assertNull(result.session.claims().text("nonce"))
        assertTrue(
            f.issuer.requests().any {
                it.url.path == "/token" && it.text().contains("code_verifier=")
            },
        )
    }

    @Test
    fun loopback() {
        val f = AuthFixture()
        val loopback = ZitadelLoopbackLogin(f.login)
        val none = ZitadelLoginStartOptions.none()
        val set =
            loopback.login(
                { address ->
                    val asked = Params.parse(URI.create(address).rawQuery)
                    f.tokens(asked.get("nonce"))
                    val back =
                        URI.create(
                            asked.get("redirect_uri") +
                                "?code=c&iss=https://id.example.com&state=" +
                                asked.get("state"),
                        )
                    HttpClient.newBuilder()
                        .proxy(HttpClient.Builder.NO_PROXY)
                        .build()
                        .sendAsync(
                            HttpRequest.newBuilder(back).build(),
                            HttpResponse.BodyHandlers.discarding(),
                        )
                },
                none,
                Duration.ofSeconds(10),
            )
        assertNotNull(set.accessToken)
        assertEquals(
            ZitadelErrorCode.TRY_AGAIN,
            code { loopback.login({ _ -> }, none, Duration.ofMillis(10)) },
        )
    }

    @Test
    fun finishRefusals() {
        val f = AuthFixture()
        val used = f.begin()
        f.login.finish(used.answer())
        assertEquals(ZitadelErrorCode.CALLBACK_INVALID, code { f.login.finish(used.answer()) })
        val cases =
            listOf(
                "code=c&state=wrong" to ZitadelErrorCode.CALLBACK_INVALID,
                "error=access_denied&state=STATE" to ZitadelErrorCode.LOGIN_REFUSED,
                "state=STATE" to ZitadelErrorCode.CALLBACK_INVALID,
                "code=c&state=STATE&iss=https://evil.example" to ZitadelErrorCode.ISSUER_MISMATCH,
            )
        for ((query, want) in cases) {
            val g = AuthFixture()
            val begun = g.begin()
            assertEquals(want, code { g.login.finish(begun.answer(query)) }, query)
            assertFalse(g.exchanged(), query)
        }
        val g = AuthFixture()
        val begun = g.begin()
        val bare =
            ZitadelHttpRequest.get(
                AuthFixture.CALLBACK + "?code=c&state=" + begun.params.get("state"),
            )
        assertEquals(ZitadelErrorCode.CALLBACK_INVALID, code { g.login.finish(bare) })
        g.clock.advance(Duration.ofSeconds(601))
        assertEquals(ZitadelErrorCode.CALLBACK_INVALID, code { g.login.finish(begun.answer()) })
        val h = AuthFixture()
        val other = h.begin()
        h.tokens("other")
        assertEquals(ZitadelErrorCode.TOKEN_INVALID, code { h.login.finish(other.answer()) })
        val i = AuthFixture()
        val teamed =
            i.begin(ZitadelLoginStartOptions.builder().team(ZitadelTeamId.of("t1")).build())
        assertEquals(ZitadelErrorCode.LOGIN_REFUSED, code { i.login.finish(teamed.answer()) })
        val j = AuthFixture()
        val refused = j.begin()
        j.issuer.answer("/token", 400, "{\"error\":\"invalid_grant\"}")
        assertEquals(ZitadelErrorCode.SERVER_REFUSED, code { j.login.finish(refused.answer()) })
    }

    @Test
    fun authorizedParty() {
        for ((azp, accepted) in listOf("app" to true, "other" to false)) {
            val f = AuthFixture()
            val begun = f.begin()
            f.issuer.answer(
                "/token",
                200,
                Json.write(
                    mapOf(
                        "access_token" to "opaque",
                        "token_type" to "Bearer",
                        "id_token" to
                            f.issuer.sign(
                                mapOf(
                                    "aud" to "app",
                                    "nonce" to begun.params.get("nonce"),
                                    "azp" to azp,
                                ),
                            ),
                    ),
                ),
            )
            if (accepted) {
                assertNotNull(f.login.finish(begun.answer()))
            } else {
                assertEquals(
                    ZitadelErrorCode.TOKEN_INVALID,
                    code { f.login.finish(begun.answer()) },
                )
            }
        }
    }

    @Test
    fun refusesAnAuthorizedPartyThatIsNull() {
        val f = AuthFixture()
        val begun = f.begin()
        f.issuer.answer(
            "/token",
            200,
            Json.write(
                mapOf(
                    "access_token" to "opaque",
                    "token_type" to "Bearer",
                    "id_token" to
                        f.issuer.sign(
                            mapOf(
                                "aud" to "app",
                                "nonce" to begun.params.get("nonce"),
                                "azp" to null,
                            ),
                        ),
                ),
            ),
        )
        assertEquals(ZitadelErrorCode.TOKEN_INVALID, code { f.login.finish(begun.answer()) })
    }

    @Test
    fun hookRefuses() {
        val cause = IllegalStateException("blocked")
        val f = AuthFixture(hooks = listOf(ZitadelLoginHook { throw cause }))
        val begun = f.begin()
        val error = assertFailsWith<ZitadelAuthException> { f.login.finish(begun.answer()) }
        assertEquals(ZitadelErrorCode.LOGIN_REFUSED, error.code())
        assertSame(cause, error.cause)
        val g =
            AuthFixture(
                hooks =
                    listOf(ZitadelLoginHook { session -> session.toBuilder().userId("x").build() }),
            )
        val changed = g.begin()
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, code { g.login.finish(changed.answer()) })
    }

    @Test
    fun assuranceRefused() {
        val f = AuthFixture()
        val begun =
            f.begin(
                ZitadelLoginStartOptions.builder()
                    .assurance(ZitadelAssurance(true, null, null))
                    .build(),
            )
        assertEquals(ZitadelErrorCode.ASSURANCE_REQUIRED, code { f.login.finish(begun.answer()) })
    }

    @Test
    fun ownStepCannotReplaceSecurityValues() {
        val step =
            object : ZitadelAuthorizeStep {
                override fun prepare(request: ZitadelAuthorizeRequest): ZitadelAuthorizeRequest {
                    request.params.set("state", "mine")
                    return request
                }
            }
        val f = AuthFixture(steps = listOf(step))
        assertEquals(
            ZitadelErrorCode.CONFIG_INVALID,
            code { f.login.start(null, ZitadelLoginStartOptions.none()) },
        )
    }

    @Test
    fun ownStepCannotChangeTheRequest() {
        for (name in listOf("scope", "request")) {
            val step =
                object : ZitadelAuthorizeStep {
                    override fun prepare(
                        request: ZitadelAuthorizeRequest,
                    ): ZitadelAuthorizeRequest {
                        request.params.set(name, "mine")
                        return request
                    }
                }
            val f = AuthFixture(steps = listOf(step))
            assertEquals(
                ZitadelErrorCode.CONFIG_INVALID,
                code { f.login.start(null, ZitadelLoginStartOptions.none()) },
                name,
            )
        }
    }

    @Test
    fun secondTabStaysValid() {
        val f = AuthFixture()
        val first = f.begin()
        val second =
            f.login.start(
                ZitadelHttpRequest.get(AuthFixture.CALLBACK).withHeader("cookie", first.cookie),
                null,
            )
        f.tokens(first.params.get("nonce"))
        val request =
            ZitadelHttpRequest.get(
                    AuthFixture.CALLBACK +
                        "?code=c&iss=https://id.example.com&state=" +
                        first.params.get("state"),
                )
                .withHeader("cookie", cookieOf(second.cookies))
        assertNotNull(f.login.finish(request))
    }

    @Test
    fun theSessionKeepsTheResourcesOfTheLogin() {
        val pay = ZitadelResourceUrl.of("https://pay.example.com")
        val calendar = ZitadelResourceUrl.of("https://calendar.example.com")
        val projects = mapOf(pay to ZitadelProjectId.of("287"))
        val f = AuthFixture()
        assertEquals(
            ZitadelErrorCode.CONFIG_INVALID,
            code {
                f.login.start(null, ZitadelLoginStartOptions.builder().projects(projects).build())
            },
        )
        val begun =
            f.begin(
                ZitadelLoginStartOptions.builder()
                    .resources(listOf(pay, calendar))
                    .projects(projects)
                    .build(),
            )
        assertTrue(begun.params.get("scope").orEmpty().contains("project:id:287:aud"))
        val session = f.login.finish(begun.answer()).session
        assertEquals("287", session.requestedResources()[pay]?.value)
        assertTrue(session.requestedResources().containsKey(calendar))
        assertNull(session.requestedResources()[calendar])
        val exchange = f.issuer.requests().first { it.url.path == "/token" }
        assertEquals(
            listOf(pay.value, calendar.value),
            Params.parse(exchange.text()).all("resource"),
        )
    }
}
