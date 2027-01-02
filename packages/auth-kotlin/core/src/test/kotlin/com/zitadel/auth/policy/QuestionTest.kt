package com.zitadel.auth.policy

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.auth.ZitadelAuthOptions
import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Params
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.testkit.ZitadelFakeUser
import java.net.URI
import java.time.Duration
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals
import kotlin.test.assertTrue

internal class QuestionTest {
    private val mcp = McpFixture()
    private val server = McpFixture.Server().tool("connect", null)
    private val endpoint = mcp.endpoint(server, McpFixture.options())
    private val consentEndpoint =
        mcp.endpoint(server, McpFixture.options().consentOrigins("https://accounts.example.com"))

    private fun ada(target: ZitadelMcpEndpoint = endpoint): ZitadelPrincipal? {
        target.handle(mcp.request("tools/call", mapOf("name" to "connect"), mapOf("sub" to "ada")))
        return server.principals.last()
    }

    private fun ask(
        opensLinks: Boolean,
        path: String,
        message: String,
        ttl: Long?,
    ): ZitadelMcpEndpoint.Asked =
        endpoint.askUrl(
            ada(),
            "connect",
            emptyMap(),
            opensLinks,
            ZitadelUrlQuestion(path, message, ttl),
        )

    private fun link(): String {
        val result = checkNotNull(ask(true, "/connect/google", "Connect first.", null).result)
        val url = Json.map(Json.map(Json.map(result["inputRequests"])["url"])["params"])["url"]
        return checkNotNull(url as? String)
    }

    private fun openLink(address: String, user: String): ZitadelUrlAnswer {
        val request =
            ZitadelFakeUser.named(user).request("GET", URI.create(address).path, mcp.clock)
        return endpoint.urlAnswer(
            ZitadelHttpRequest.get(address).withHeader("cookie", request.header("cookie")),
        )
    }

    private fun refused(address: String, user: String): ZitadelErrorCode =
        assertFailsWith<ZitadelAuthException> { openLink(address, user) }.code()

    private fun consent(link: String, opensLinks: Boolean): ZitadelMcpEndpoint.Asked =
        consentEndpoint.askConsent(
            ada(consentEndpoint),
            "connect",
            emptyMap(),
            opensLinks,
            ZitadelAuthException.consentRequired(link, "terms", null),
        )

    private fun linkOf(asked: ZitadelMcpEndpoint.Asked): String {
        val url = Json.map(Json.map(Json.map(asked.result)["inputRequests"])["url"])
        val params = Json.map(url["params"])
        return checkNotNull(params["url"] as? String)
    }

    @Test
    fun asksWithALinkAndTakesTheAnswerOfThatUserOnce() {
        val address = link()
        assertTrue(address.startsWith("https://mcp.example.com/connect/google?question="), address)
        assertFalse(
            checkNotNull(Params.parse(URI.create(address).rawQuery).get("question")).isEmpty(),
        )
        openLink(address, "ada").complete()
        assertTrue(ask(true, "/connect/google", "Connect first.", null).answered)
        assertFalse(ask(true, "/connect/google", "Connect first.", null).answered)
    }

    @Test
    fun refusesAnotherUserAChangedLinkAndAnOldQuestion() {
        val address = link()
        assertEquals(ZitadelErrorCode.PERMISSION_MISSING, refused(address, "eve"))
        assertEquals(ZitadelErrorCode.CALLBACK_INVALID, refused(address + "x", "ada"))
        mcp.clock.advance(Duration.ofSeconds(601))
        assertEquals(ZitadelErrorCode.CALLBACK_INVALID, refused(address, "ada"))
    }

    @Test
    fun theSameQuestionUnderTwoIssuersGetsADifferentKey() {
        val otherAuth =
            ZitadelAuth(
                ZitadelAuthConfig.builder()
                    .issuer("https://other.example.com")
                    .clientId("app")
                    .redirectUrl("https://app.example.com/auth/callback")
                    .secrets(ZitadelFakeUser.TEST_SECRET)
                    .lifetime(3600, 86_400)
                    .build(),
                ZitadelAuthOptions.builder().http(mcp.issuer).clock(mcp.clock).build(),
            )
        val otherEndpoint = ZitadelMcpEndpoint(otherAuth, server, McpFixture.options())
        val question = ZitadelUrlQuestion("/connect/google", "Connect first.", null)
        val here =
            checkNotNull(ask(true, "/connect/google", "Connect first.", null).result)[
                "requestState"]
        val there =
            checkNotNull(otherEndpoint.askUrl(ada(), "connect", emptyMap(), true, question).result)[
                "requestState"]
        assertNotEquals(here, there)
    }

    @Test
    fun givesTheLinkAsTextToAClientThatCannotOpenOne() {
        val result = checkNotNull(ask(false, "/connect/google", "Connect first.", null).result)
        assertEquals(true, result["isError"])
        assertTrue(Json.write(result["content"]).contains("/connect/google?question="))
    }

    @Test
    fun refuses() {
        val cases =
            listOf(
                Triple("https://evil.example/x", "m", null),
                Triple("//evil.example/x", "m", null),
                Triple("/connect", "", null),
                Triple("/connect", "m", 3601L),
            )
        for ((path, message, ttl) in cases) {
            val error =
                assertFailsWith<ZitadelAuthException>(path) { ask(true, path, message, ttl) }
            assertEquals("question", error.field())
        }
    }

    @Test
    fun offersALinkOnTheLoginServerOrAListedOrigin() {
        for (link in
            listOf(
                "https://zitadel.example.com/consent?id=1",
                "https://accounts.example.com/consent",
            )) {
            assertEquals(link, linkOf(consent(link, true)))
        }
    }

    @Test
    fun refusesAnyOtherLink() {
        val links =
            listOf(
                "https://evil.example/consent",
                "http://zitadel.example.com/consent",
                "https://zitadel.example.com@evil.example/consent",
                "https://zitadel.example.com.evil.example/consent",
                "http://accounts.example.com/consent",
            )
        for (link in links) {
            val error = assertFailsWith<ZitadelAuthException>(link) { consent(link, true) }
            assertEquals("consentUrl", error.field())
        }
    }

    @Test
    fun givesNoLinkToAClientThatCannotOpenOne() {
        val result = checkNotNull(consent("https://accounts.example.com/consent", false).result)
        assertEquals(true, result["isError"])
        assertFalse(Json.write(result["content"]).contains("https://"))
    }

    @Test
    fun refusesAnOriginWithAPathOrAnHttpScheme() {
        val error =
            assertFailsWith<ZitadelAuthException> {
                mcp.endpoint(
                    server,
                    McpFixture.options().consentOrigins("http://accounts.example.com"),
                )
            }
        assertEquals("consentOrigins", error.field())
    }
}
