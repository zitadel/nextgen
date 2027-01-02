package com.zitadel.auth.mcp

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.auth.ZitadelAuthOptions
import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.dialect.ZitadelExpectation
import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.guard.ZitadelRejectOptions
import com.zitadel.auth.identifier.ZitadelAudience
import com.zitadel.auth.identifier.ZitadelIssuer
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelRole
import com.zitadel.auth.policy.ZitadelMcpEndpoint
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.testkit.ZitadelFakeIssuer
import com.zitadel.auth.testkit.ZitadelFakeUser
import com.zitadel.auth.testkit.ZitadelFixedClock
import io.ktor.client.request.get
import io.ktor.client.request.header
import io.ktor.client.request.post
import io.ktor.client.request.setBody
import io.ktor.client.statement.HttpResponse
import io.ktor.client.statement.bodyAsText
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.server.routing.routing
import io.ktor.server.testing.ApplicationTestBuilder
import io.ktor.server.testing.testApplication
import io.modelcontextprotocol.kotlin.sdk.server.Server
import io.modelcontextprotocol.kotlin.sdk.server.ServerOptions
import io.modelcontextprotocol.kotlin.sdk.types.CallToolResult
import io.modelcontextprotocol.kotlin.sdk.types.Implementation
import io.modelcontextprotocol.kotlin.sdk.types.ServerCapabilities
import io.modelcontextprotocol.kotlin.sdk.types.TextContent
import io.modelcontextprotocol.kotlin.sdk.types.ToolSchema
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

private const val URL = "https://mcp.example.com/mcp"
private const val PATH = "/mcp"
private val HOSTS = listOf("localhost")
private const val METADATA = "/.well-known/oauth-protected-resource/mcp"
private const val PROTOCOL = "2025-03-26"
private const val INITIALIZE =
    """{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"$PROTOCOL","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}"""

private val ADA = ZitadelFakeUser("ada", "t", listOf("admin"), emptyList(), false, false)
private val BOB = ZitadelFakeUser("bob", "t", emptyList(), emptyList(), false, false)

private class Fixture {
    val clock = ZitadelFixedClock(1_800_000_000L)
    val issuer = ZitadelFakeIssuer("https://zitadel.example.com", clock)
    val auth =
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
    val guard =
        auth
            .guards()
            .reject(
                ZitadelRejectOptions.of(
                    ZitadelExpectation(ZitadelIssuer.of(issuer.issuer()), ZitadelAudience.of(URL)),
                ),
            )

    fun bearer(user: ZitadelFakeUser): String = "Bearer " + issuer.token(user, URL)

    /** The server of a session: whoami answers with the caller, admin_only with a role rule. */
    fun server(caller: ZitadelPrincipal): Server {
        val server =
            Server(
                Implementation(name = "test", version = "0.0.0"),
                ServerOptions(
                    capabilities = ServerCapabilities(tools = ServerCapabilities.Tools()),
                ),
            )
        server.addTool("whoami", "Says who called", ToolSchema()) { _ ->
            CallToolResult(content = listOf(TextContent(text = caller.id.value)))
        }
        server.addTool("admin_only", "Needs the admin role", ToolSchema()) { _ ->
            val admin = caller.hasRole(ZitadelRole.of("admin"))
            CallToolResult(
                content = listOf(TextContent(text = if (admin) "granted" else "denied")),
                isError = !admin,
            )
        }
        return server
    }
}

private suspend fun ApplicationTestBuilder.rpc(
    body: String,
    bearer: String?,
    session: String?,
): HttpResponse =
    client.post("http://localhost$PATH") {
        header(HttpHeaders.Host, "localhost")
        header(HttpHeaders.Accept, "application/json, text/event-stream")
        header(HttpHeaders.ContentType, ContentType.Application.Json.toString())
        header("MCP-Protocol-Version", PROTOCOL)
        if (bearer != null) header(HttpHeaders.Authorization, bearer)
        if (session != null) header("Mcp-Session-Id", session)
        setBody(body)
    }

class ZitadelMcpTest {
    @Test
    fun noTokenIsRefusedWith401BeforeTheServerSeesIt() = testApplication {
        val fixture = Fixture()
        application { zitadelMcp(fixture.auth, PATH, fixture.guard, HOSTS) { fixture.server(it) } }
        val response = rpc(INITIALIZE, null, null)
        assertEquals(HttpStatusCode.Unauthorized, response.status)
    }

    @Test
    fun aSessionRefusesAnotherCallerWith404() = testApplication {
        val fixture = Fixture()
        application { zitadelMcp(fixture.auth, PATH, fixture.guard, HOSTS) { fixture.server(it) } }
        val created = rpc(INITIALIZE, fixture.bearer(ADA), null)
        assertEquals(HttpStatusCode.OK, created.status, created.bodyAsText())
        val session =
            assertNotNull(
                created.headers["Mcp-Session-Id"],
                created.status.toString() +
                    " " +
                    created.bodyAsText() +
                    " " +
                    created.headers.names(),
            )
        val other =
            rpc(
                """{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}""",
                fixture.bearer(BOB),
                session,
            )
        assertEquals(HttpStatusCode.NotFound, other.status)
    }

    @Test
    fun aSessionRefusesTheSameUserWithOtherRightsWith404() = testApplication {
        val fixture = Fixture()
        application { zitadelMcp(fixture.auth, PATH, fixture.guard, HOSTS) { fixture.server(it) } }
        val created = rpc(INITIALIZE, fixture.bearer(ADA), null)
        assertEquals(HttpStatusCode.OK, created.status, created.bodyAsText())
        val session = assertNotNull(created.headers["Mcp-Session-Id"])
        val withoutRoles = ZitadelFakeUser("ada", "t", emptyList(), emptyList(), false)
        val other =
            rpc(
                """{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}""",
                fixture.bearer(withoutRoles),
                session,
            )
        assertEquals(HttpStatusCode.NotFound, other.status)
    }

    @Test
    fun aSessionWithoutAnOwnerIsNeverAdopted() = testApplication {
        val fixture = Fixture()
        application { zitadelMcp(fixture.auth, PATH, fixture.guard, HOSTS) { fixture.server(it) } }
        val response =
            rpc(
                """{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}""",
                fixture.bearer(ADA),
                "never-issued",
            )
        assertEquals(HttpStatusCode.NotFound, response.status)
    }

    @Test
    fun theCreatorOfASessionCallsToolsAndTheToolSeesTheCaller() = testApplication {
        val fixture = Fixture()
        application { zitadelMcp(fixture.auth, PATH, fixture.guard, HOSTS) { fixture.server(it) } }
        val created = rpc(INITIALIZE, fixture.bearer(ADA), null)
        val session =
            assertNotNull(
                created.headers["Mcp-Session-Id"],
                created.status.toString() +
                    " " +
                    created.bodyAsText() +
                    " " +
                    created.headers.names(),
            )
        val call =
            rpc(
                """{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"whoami","arguments":{}}}""",
                fixture.bearer(ADA),
                session,
            )
        assertEquals(HttpStatusCode.OK, call.status)
        assertTrue(call.bodyAsText().contains("\"text\":\"ada\""), call.bodyAsText())
    }

    @Test
    fun aRoleRuleInAToolRefusesACallerWithoutTheRole() = testApplication {
        val fixture = Fixture()
        application { zitadelMcp(fixture.auth, PATH, fixture.guard, HOSTS) { fixture.server(it) } }
        val created = rpc(INITIALIZE, fixture.bearer(BOB), null)
        val session =
            assertNotNull(
                created.headers["Mcp-Session-Id"],
                created.status.toString() +
                    " " +
                    created.bodyAsText() +
                    " " +
                    created.headers.names(),
            )
        val call =
            rpc(
                """{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"admin_only","arguments":{}}}""",
                fixture.bearer(BOB),
                session,
            )
        assertTrue(call.bodyAsText().contains("denied"), call.bodyAsText())
    }

    @Test
    fun protectedResourceMetadataIsServedByTheApp() = testApplication {
        val fixture = Fixture()
        val endpoint =
            ZitadelMcpEndpoint(
                fixture.auth,
                ZitadelMcpEndpoint.Handler { _, _ -> ZitadelHttpResponse.of(404) },
                ZitadelMcpEndpoint.options(ZitadelResourceUrl.of(URL)),
            )
        application { routing { zitadelMcpMetadata(endpoint, METADATA) } }
        val response = client.get(METADATA)
        assertEquals(HttpStatusCode.OK, response.status)
        assertTrue(response.bodyAsText().contains(URL), response.bodyAsText())
    }
}
