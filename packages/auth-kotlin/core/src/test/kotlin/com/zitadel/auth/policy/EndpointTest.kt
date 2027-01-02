package com.zitadel.auth.policy

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.auth.ZitadelAuthOptions
import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.dialect.ZitadelPrincipalKind
import com.zitadel.auth.dialect.ZitadelTokenVerifier
import com.zitadel.auth.dialect.ZitadelV5Dialect
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.identifier.ZitadelAudience
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelRole
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.internal.Json
import com.zitadel.auth.jose.TestKeys
import com.zitadel.auth.jose.ZitadelClaims
import com.zitadel.auth.permission.ZitadelAnswer
import com.zitadel.auth.permission.ZitadelDecider
import com.zitadel.auth.permission.ZitadelQuestion
import com.zitadel.auth.policy.McpFixture.Companion.URL
import com.zitadel.auth.policy.McpFixture.Companion.message
import com.zitadel.auth.policy.McpFixture.Companion.options
import com.zitadel.auth.policy.McpFixture.Companion.post
import com.zitadel.auth.policy.McpFixture.Server
import com.zitadel.auth.port.ZitadelAddOutcome
import com.zitadel.auth.port.ZitadelCache
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.port.ZitadelMemoryCache
import com.zitadel.auth.port.ZitadelQuota
import com.zitadel.auth.proof.ZitadelDPoPChecker
import com.zitadel.auth.proof.ZitadelDPoPSender
import com.zitadel.auth.proof.ZitadelHttpSignatureChecker
import com.zitadel.auth.proof.ZitadelHttpSignatureSender
import com.zitadel.auth.proof.ZitadelProofChecker
import com.zitadel.auth.proof.ZitadelReplayGuard
import com.zitadel.auth.telemetry.ZitadelAttributes
import com.zitadel.auth.telemetry.ZitadelTelemetry
import com.zitadel.auth.testkit.ZitadelFakeUser
import java.net.URI
import java.time.Duration
import java.util.Base64
import java.util.concurrent.CompletableFuture
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

internal class EndpointTest {
    private companion object {
        const val MCP_RULES =
            "{\"open\":{\"public\":true},\"plain\":null,\"admin\":{\"roles\":[\"admin\",\"owner\"]},\"scoped\":{" +
                "\"scopes\":[\"todos:delete\"]},\"strong\":{\"login\":{\"mfa\":true}},\"team\":{\"team\":{\"argument" +
                "\":\"team_id\"}},\"broken\":{\"public\":\"yes\"}}"

        const val MCP_RESOURCES =
            "{\"doc://secret\":{\"roles\":[\"owner\"]},\"todo://secret\":{\"roles\":[\"owner\"]}}"

        const val MCP_RESOURCE_TEMPLATES =
            "{\"doc://{+path}\":{},\"todo://item/{id}\":{\"roles\":[\"owner\"]}}"

        const val MCP_PROMPTS = "{\"audit\":{\"roles\":[\"owner\"]}}"

        const val MCP_MALFORMED_RULES =
            "[{\"rols\":[\"a\"]},{\"public\":\"false\"},{\"roles\":[\"\"]},{\"login\":{\"maxAgeSeconds\":0}},{\"c" +
                "allers\":[]},{\"callers\":[\"robot\"]},{\"public\":true,\"roles\":[\"a\"]},\"public\",null]"

        const val MCP_CALLERS =
            "{\"ada\":{\"team\":\"acme\",\"roles\":[],\"scopes\":[],\"mfa\":false},\"boss\":{\"team\":\"acme\",\"" +
                "roles\":[\"admin\",\"owner\"],\"scopes\":[\"todos:delete\"],\"mfa\":true},\"lead\":{\"team\":" +
                "\"acme\",\"roles\":[\"owner\"],\"scopes\":[],\"mfa\":false}}"

        const val MCP_CASES =
            "[{\"name\":\"list without a token\",\"caller\":null,\"status\":200,\"body\":{\"jsonrpc\":\"2.0\",\"i" +
                "d\":1,\"method\":\"tools/list\"},\"contains\":\"open\"},{\"name\":\"public without a token\",\"calle" +
                "r\":null,\"status\":200,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":" +
                "{\"name\":\"open\",\"arguments\":{}}}},{\"name\":\"no token\",\"caller\":null,\"status\":401,\"body" +
                "\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"plain\",\"argument" +
                "s\":{}}},\"contains\":\"resource_metadata\"},{\"name\":\"unknown tool without a token\",\"caller\":n" +
                "ull,\"status\":401,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"na" +
                "me\":\"nope\",\"arguments\":{}}}},{\"name\":\"token\",\"caller\":\"ada\",\"status\":200,\"body\":{\"" +
                "jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"plain\",\"arguments\":{}" +
                "}}},{\"name\":\"no role\",\"caller\":\"ada\",\"status\":403,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1," +
                "\"method\":\"tools/call\",\"params\":{\"name\":\"admin\",\"arguments\":{}}}},{\"name\":\"role\",\"ca" +
                "ller\":\"boss\",\"status\":200,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"pa" +
                "rams\":{\"name\":\"admin\",\"arguments\":{}}}},{\"name\":\"one of two roles\",\"caller\":\"lead\"," +
                "\"status\":403,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{" +
                "\"name\":\"admin\",\"arguments\":{}}}},{\"name\":\"no scope\",\"caller\":\"ada\",\"status\":" +
                "403,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"scoped\"" +
                ",\"arguments\":{}}},\"contains\":\"insufficient_scope\"},{\"name\":\"scope\",\"caller\":\"boss\",\"s" +
                "tatus\":200,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"" +
                "scoped\",\"arguments\":{}}}},{\"name\":\"weak login\",\"caller\":\"ada\",\"status\":401,\"body\":{\"" +
                "jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"strong\",\"arguments\":{" +
                "}}},\"contains\":\"insufficient_user_authentication\"},{\"name\":\"strong login\",\"caller\":\"boss" +
                "\",\"status\":200,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"nam" +
                "e\":\"strong\",\"arguments\":{}}}},{\"name\":\"own team\",\"caller\":\"ada\",\"status\":200,\"body\"" +
                ":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"team\",\"arguments\"" +
                ":{\"team_id\":\"acme\"}}}},{\"name\":\"other team\",\"caller\":\"ada\",\"status\":403,\"body\":{\"js" +
                "onrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"team\",\"arguments\":{\"te" +
                "am_id\":\"evil\"}}}},{\"name\":\"unknown tool\",\"caller\":\"ada\",\"status\":403,\"body\":{\"jsonrp" +
                "c\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"nope\",\"arguments\":{}}}},{\"" +
                "name\":\"unknown resource subscription\",\"caller\":\"ada\",\"status\":403,\"body\":{\"jsonrpc\":\"2" +
                ".0\",\"id\":1,\"method\":\"subscriptions/listen\",\"params\":{\"notifications\":{\"resourceSubscript" +
                "ions\":[\"todo://x\"]}}}},{\"name\":\"unknown completion reference\",\"caller\":\"ada\",\"status\":4" +
                "03,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"completion/complete\",\"params\":{\"ref\":{\"" +
                "type\":\"ref/other\"}}}},{\"name\":\"subscribe to unknown resource\",\"caller\":\"ada\",\"status\":4" +
                "03,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"resources/subscribe\",\"params\":{\"uri\":\"t" +
                "odo://x\"}}},{\"name\":\"broken rule\",\"caller\":\"ada\",\"status\":500,\"body\":{\"jsonrpc\":\"2.0" +
                "\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"broken\",\"arguments\":{}}}},{\"name\":" +
                "\"repeated key\",\"caller\":\"boss\",\"status\":400,\"request\":\"{\\\"jsonrpc\\\":\\\"2.0\\\",\\\"i" +
                "d\\\":1,\\\"method\\\":\\\"ping\\\",\\\"method\\\":\\\"tools/call\\\"}\"},{\"name\":\"key in another" +
                " case\",\"caller\":\"boss\",\"status\":400,\"request\":\"{\\\"jsonrpc\\\":\\\"2.0\\\",\\\"id\\\":1," +
                "\\\"Method\\\":\\\"tools/call\\\"}\"},{\"name\":\"name in another case\",\"caller\":\"boss\",\"statu" +
                "s\":400,\"request\":\"{\\\"jsonrpc\\\":\\\"2.0\\\",\\\"id\\\":1,\\\"method\\\":\\\"tools/call\\\",\\" +
                "\"params\\\":{\\\"NAME\\\":\\\"admin\\\"}}\"},{\"name\":\"batch\",\"caller\":\"boss\",\"status\":400" +
                ",\"request\":\"[{\\\"jsonrpc\\\":\\\"2.0\\\",\\\"id\\\":1,\\\"method\\\":\\\"ping\\\"}]\"},{\"name\"" +
                ":\"resources/subscribe on a protected resource\",\"caller\":\"ada\",\"body\":{\"jsonrpc\":\"2.0\",\"" +
                "id\":1,\"method\":\"resources/subscribe\",\"params\":{\"uri\":\"todo://secret\"}},\"status\":403},{" +
                "\"name\":\"resources/unsubscribe on a protected resource\",\"caller\":\"ada\",\"body\":{\"jsonrpc\":" +
                "\"2.0\",\"id\":1,\"method\":\"resources/unsubscribe\",\"params\":{\"uri\":\"todo://secret\"}},\"stat" +
                "us\":403},{\"name\":\"resources/read on a protected resource\",\"caller\":\"ada\",\"body\":{\"jsonrp" +
                "c\":\"2.0\",\"id\":1,\"method\":\"resources/read\",\"params\":{\"uri\":\"todo://secret\"}},\"status" +
                "\":403},{\"name\":\"completion on a protected prompt\",\"caller\":\"ada\",\"body\":{\"jsonrpc\":\"2." +
                "0\",\"id\":1,\"method\":\"completion/complete\",\"params\":{\"ref\":{\"type\":\"ref/prompt\",\"name" +
                "\":\"audit\"},\"argument\":{\"name\":\"a\",\"value\":\"\"}}},\"status\":403},{\"name\":\"protected p" +
                "rompt\",\"caller\":\"ada\",\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"prompts/get\",\"param" +
                "s\":{\"name\":\"audit\"}},\"status\":403},{\"name\":\"protected prompt with the role\",\"caller\":\"" +
                "boss\",\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"prompts/get\",\"params\":{\"name\":\"audi" +
                "t\"}},\"status\":200},{\"name\":\"invalid UTF-8\",\"caller\":\"boss\",\"requestBase64\":\"eyJqc29ucn" +
                "BjIjoiMi4wIiwiaWQiOjEsIm1ldGhvZCI6InRvb2xzL2NhbGwiLCJwYXJhbXMiOnsibmFtZSI6ImFkbf9pbiJ9fQ==\",\"statu" +
                "s\":400},{\"name\":\"completion on a protected resource template\",\"caller\":\"ada\",\"status\":403" +
                ",\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"completion/complete\",\"params\":{\"ref\":{\"ty" +
                "pe\":\"ref/resource\",\"uri\":\"todo://item/{id}\"},\"argument\":{\"name\":\"id\",\"value\":\"1\"}}}" +
                "},{\"name\":\"read of a protected resource template\",\"caller\":\"ada\",\"status\":403,\"body\":{\"" +
                "jsonrpc\":\"2.0\",\"id\":1,\"method\":\"resources/read\",\"params\":{\"uri\":\"todo://item/7\"}}},{" +
                "\"name\":\"a template serves another address\",\"caller\":\"ada\",\"status\":200,\"body\":{\"jsonrpc" +
                "\":\"2.0\",\"id\":1,\"method\":\"resources/read\",\"params\":{\"uri\":\"doc://public\"}}},{\"name\":" +
                "\"the static resource with the role\",\"caller\":\"boss\",\"status\":200,\"body\":{\"jsonrpc\":\"2.0" +
                "\",\"id\":1,\"method\":\"resources/read\",\"params\":{\"uri\":\"doc://secret\"}}},{\"name\":\"anothe" +
                "r spelling of a static resource: doc://secret/\",\"caller\":\"ada\",\"status\":403,\"body\":{\"jsonr" +
                "pc\":\"2.0\",\"id\":1,\"method\":\"resources/read\",\"params\":{\"uri\":\"doc://secret/\"}}}," +
                "{\"name\"" +
                ":\"another spelling of a static resource: doc://secret?x=1\",\"caller\":\"ada\",\"status\":403,\"b" +
                "ody\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"resources/read\",\"params\":{\"uri\":\"doc://secret" +
                "?x=1\"}}},{\"name\":\"another spelling of a static resource: doc://./secret\",\"caller\":\"ada\",\"s" +
                "tatus\":403,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"resources/read\",\"params\":{\"uri\"" +
                ":\"doc://./secret\"}}},{\"name\":\"another spelling of a static resource: doc://../secret\",\"caller" +
                "\":\"ada\",\"status\":403,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"resources/read\",\"par" +
                "ams\":{\"uri\":\"doc://../secret\"}}},{\"name\":\"another spelling of a static resource: doc:///secr" +
                "et\",\"caller\":\"ada\",\"status\":403,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"resources" +
                "/read\",\"params\":{\"uri\":\"doc:///secret\"}}},{\"name\":\"another spelling of a static resource: " +
                "doc:/secret\",\"caller\":\"ada\",\"status\":403,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"" +
                "resources/read\",\"params\":{\"uri\":\"doc:/secret\"}}},{\"name\":\"another spelling of a static res" +
                "ource: doc:secret\",\"caller\":\"ada\",\"status\":403,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"metho" +
                "d\":\"resources/read\",\"params\":{\"uri\":\"doc:secret\"}}},{\"name\":\"another spelling of a stati" +
                "c resource: doc://%2E/secret\",\"caller\":\"ada\",\"status\":403,\"body\":{\"jsonrpc\":\"2.0\",\"id" +
                "\":1,\"method\":\"resources/read\",\"params\":{\"uri\":\"doc://%2E/secret\"}}}]"

        const val MCP_GATE_CALLERS =
            "{\"ada\":{\"team\":\"acme\",\"roles\":[],\"scopes\":[]},\"boss\":{\"team\":\"acme\",\"roles\":[\"adm" +
                "in\"],\"scopes\":[\"todos:delete\"]}}"

        const val MCP_GATE_SESSIONS =
            "[{\"name\":\"the first token claims a session without one\",\"opener\":null,\"requests\":[{\"caller" +
                "\":null,\"method\":\"tools/list\",\"status\":200},{\"caller\":\"ada\",\"method\":\"tools/call\",\"st" +
                "atus\":200},{\"caller\":\"ada\",\"method\":\"tools/list\",\"status\":200},{\"caller\":\"boss\",\"met" +
                "hod\":\"tools/list\",\"status\":404},{\"caller\":null,\"method\":\"tools/list\",\"status\":404},{\"c" +
                "aller\":null,\"method\":\"tools/call\",\"status\":401},{\"caller\":\"ada\",\"method\":\"tools/call\"" +
                ",\"status\":200}]},{\"name\":\"a session opened with a token\",\"opener\":\"ada\",\"requests\":[{\"c" +
                "aller\":\"boss\",\"method\":\"tools/list\",\"status\":404},{\"caller\":null,\"method\":\"tools/list" +
                "\",\"status\":404},{\"caller\":null,\"method\":\"tools/call\",\"status\":401},{\"caller\":\"ada\",\"" +
                "method\":\"tools/list\",\"status\":200}]}]"

        const val MCP_GATE_URIS =
            "{\"resources\":{\"https://tools.example/secret\":{\"roles\":[\"admin\"]},\"note://vault/secret\":{\"" +
                "roles\":[\"admin\"]},\"file:///docs/admin\":{\"roles\":[\"admin\"]},\"http://tools.example/plain\":{" +
                "\"roles\":[\"admin\"]},\"https://[::1]/secret\":{\"roles\":[\"admin\"]},\"doc://list\":null},\"templ" +
                "ates\":[\"doc://{+path}\",\"https://{+rest}\",\"http://{+rest}\",\"note://{+rest}\",\"file://{+rest}" +
                "\"],\"cases\":[{\"caller\":\"ada\",\"uri\":\"doc://a%20b\",\"status\":200},{\"caller\":\"ada\",\"uri" +
                "\":\"doc://a%3Ab\",\"status\":200},{\"caller\":\"ada\",\"uri\":\"doc://list\",\"status\":200},{\"cal" +
                "ler\":\"ada\",\"uri\":\"doc://list?page=2\",\"status\":403},{\"caller\":\"ada\",\"uri\":\"https://to" +
                "ols.example/other\",\"status\":200},{\"caller\":\"boss\",\"uri\":\"https://tools.example/secret\",\"" +
                "status\":200},{\"caller\":\"ada\",\"uri\":\"https://tools.example/secret\",\"status\":403},{\"caller" +
                "\":\"ada\",\"uri\":\"https://tools.example./secret\",\"status\":403},{\"caller\":\"ada\",\"uri\":\"h" +
                "ttps://u@tools.example/secret\",\"status\":403},{\"caller\":\"ada\",\"uri\":\"https://tools.example:" +
                "443/secret\",\"status\":403},{\"caller\":\"ada\",\"uri\":\"https://u@tools.example.:443/secret\",\"s" +
                "tatus\":403},{\"caller\":\"ada\",\"uri\":\"https://tools.example:/secret\",\"status\":403},{\"caller" +
                "\":\"ada\",\"uri\":\"https://tools.example:0443/secret\",\"status\":403},{\"caller\":\"ada\",\"uri\"" +
                ":\"file://u@/docs/admin\",\"status\":403},{\"caller\":\"ada\",\"uri\":\"https://u:pw@tools.example/s" +
                "ecret/\",\"status\":403},{\"caller\":\"ada\",\"uri\":\"http://tools.example:80/plain\",\"status\":40" +
                "3},{\"caller\":\"ada\",\"uri\":\"https://[::1]:443/secret\",\"status\":403},{\"caller\":\"ada\",\"ur" +
                "i\":\"https://tools.example:8443/secret\",\"status\":200},{\"caller\":\"ada\",\"uri\":\"https://tool" +
                "s.example.org/secret\",\"status\":200},{\"caller\":\"ada\",\"uri\":\"note://vault./secret\",\"status" +
                "\":403},{\"caller\":\"ada\",\"uri\":\"note://u@vault/secret\",\"status\":403},{\"caller\":\"ada\",\"" +
                "uri\":\"note://vault/other\",\"status\":200}]}"

        const val MCP_GATE_ADDRESSES =
            "[{\"resource\":\"https://tools.example.com:443/mcp\",\"allowed\":[],\"host\":\"tools.example.com\"," +
                "\"origin\":\"https://tools.example.com\",\"status\":204},{\"resource\":\"https://tools.example.com/m" +
                "cp\",\"allowed\":[],\"host\":\"tools.example.com:443\",\"origin\":\"https://tools.example.com:443\"," +
                "\"status\":204},{\"resource\":\"http://localhost:80/mcp\",\"allowed\":[],\"host\":\"localhost\",\"or" +
                "igin\":\"http://localhost\",\"status\":204},{\"resource\":\"https://tools.example.com/mcp\",\"allowe" +
                "d\":[\"https://app.example.com:443\"],\"host\":\"tools.example.com\",\"origin\":\"https://app.exampl" +
                "e.com\",\"status\":204},{\"resource\":\"https://tools.example.com/mcp\",\"allowed\":[\"http://app.ex" +
                "ample.com\"],\"host\":\"tools.example.com\",\"origin\":\"http://app.example.com:80\",\"status\":204}" +
                ",{\"resource\":\"https://tools.example.com/mcp\",\"allowed\":[\"https://app.example.com:8443\"],\"ho" +
                "st\":\"tools.example.com\",\"origin\":\"https://app.example.com\",\"status\":403},{\"resource\":\"ht" +
                "tps://tools.example.com:443/mcp\",\"allowed\":[],\"host\":\"other.example.com\",\"origin\":\"https:/" +
                "/tools.example.com\",\"status\":421}]"

        const val MCP_GATE_STREAMS =
            "[{\"opener\":null,\"caller\":null,\"method\":\"GET\",\"status\":200},{\"opener\":null,\"caller\":nul" +
                "l,\"method\":\"DELETE\",\"status\":204},{\"opener\":\"ada\",\"caller\":null,\"method\":\"GET\",\"sta" +
                "tus\":404},{\"opener\":\"ada\",\"caller\":null,\"method\":\"DELETE\",\"status\":404},{\"opener\":\"a" +
                "da\",\"caller\":\"boss\",\"method\":\"DELETE\",\"status\":404}]"

        const val MCP_GATE_NO_ANONYMOUS_LISTING = "{\"method\":\"tools/list\",\"status\":401}"

        const val OWN = "https://mcp.example.com"

        val CLAIMS: Map<String, Any?> = emptyMap()

        val PARAMS: Map<String, Any?> =
            mapOf(
                "protocolVersion" to "2025-06-18",
                "capabilities" to emptyMap<String, Any>(),
                "clientInfo" to mapOf("name" to "c", "version" to "1"),
            )

        fun todos(): Server {
            val admin = ZitadelPolicy.ofRoles("admin", "owner")
            return Server()
                .tool("open", ZitadelPolicy.builder().isPublic(true).meta())
                .tool("plain", null)
                .tool("admin", admin)
                .tool("scoped", ZitadelPolicy.ofScopes("todos:delete"))
                .tool(
                    "own_team",
                    ZitadelPolicy.builder().team(ZitadelTeamRule(null, "team_id")).meta(),
                )
                .tool(
                    "strong",
                    ZitadelPolicy.builder().login(ZitadelLoginRule(true, null, null)).meta(),
                )
                .tool("broken", mapOf(ZitadelPolicy.ACCESS_KEY to mapOf("nonsense" to true)))
                .template("todo://{id}", null)
                .resource("todo://archive", admin)
        }

        fun notes(): Server {
            val admin = ZitadelPolicy.ofRoles("admin")
            val server =
                Server()
                    .tool("plain", null)
                    .tool("secret", admin)
                    .tool("typed", null)
                    .resource("note://vault", admin)
                    .resource("note://x/a b", admin)
                    .resource("note://x/\u00e9", admin)
                    .template("note://{+path}", null)
            server.schemas["typed"] =
                mapOf(
                    "type" to "object",
                    "properties" to
                        mapOf(
                            "city" to
                                mapOf(
                                    "type" to "object",
                                    "properties" to mapOf("zip" to mapOf("type" to "string")),
                                ),
                        ),
                )
            return server
        }

        fun exact(): Server {
            val owner = ZitadelPolicy.ofRoles("owner")
            return Server()
                .template("{+uri}", ZitadelPolicy.builder().isPublic(true).meta())
                .resource("https://files.example/admin", owner)
                .resource("note://files.example/admin", owner)
        }

        fun hard(): Server {
            val admin = ZitadelPolicy.ofRoles("admin")
            val open = ZitadelPolicy.builder().isPublic(true).meta()
            return Server()
                .tool("plain", null)
                .tool("pub", open)
                .tool("admin", admin)
                .tool(
                    "owner_team",
                    ZitadelPolicy.builder().team(ZitadelTeamRule(true, null)).meta(),
                )
                .tool("scoped", ZitadelPolicy.ofScopes("todos:delete"))
                .tool(
                    "machine",
                    ZitadelPolicy.builder().callers(ZitadelPrincipalKind.SERVICE).meta(),
                )
                .template("note://{id}", admin)
                .template("note://{+rest}", open)
                .template("https://files.example/{+path}", null)
                .resource("note://hidden", open)
                .prompt("ask", admin)
        }

        fun sessionful(server: ZitadelMcpEndpoint.Handler): ZitadelMcpEndpoint.Handler =
            ZitadelMcpEndpoint.Handler { request, principal ->
                val response = server.handle(request, principal)
                if (request.header("mcp-session-id") != null) {
                    response
                } else {
                    response.withHeader("mcp-session-id", "s1")
                }
            }

        fun call(name: String): Map<String, Any?> = mapOf("name" to name)

        fun bare(method: String, mcp: McpFixture, claims: Map<String, Any?>?): ZitadelHttpRequest {
            val request = ZitadelHttpRequest.of(method, URL).withHeader("host", "mcp.example.com")
            return if (claims == null) {
                request
            } else {
                request.withHeader("authorization", "Bearer " + mcp.token(claims))
            }
        }

        fun field(build: () -> Unit): String? =
            assertFailsWith<ZitadelAuthException> { build() }.field()

        fun says(response: ZitadelHttpResponse): String =
            response.header("www-authenticate").toString() + "\n" + response.text()

        fun nonce(): ZitadelSealer =
            ZitadelSealer(listOf(ZitadelSecret.of(ZitadelFakeUser.TEST_SECRET)))

        fun table(delimiter: Char, vararg lines: String): List<List<String?>> = lines.map { line ->
            line.split(delimiter).map { cell ->
                when (val text = cell.trim()) {
                    "" -> null
                    "''" -> ""
                    else -> text
                }
            }
        }

        fun number(value: Any?): Int = checkNotNull(value as? Number).toInt()
    }

    class Configuration {
        private val mcp = McpFixture()

        @Test
        fun refusesToStartWithAWrong() {
            for (name in listOf("resourceUrl", "metadataUrl", "bodyLimit", "callers", "origins")) {
                assertEquals(
                    name,
                    field {
                        val config =
                            if (name == "resourceUrl") {
                                ZitadelMcpEndpoint.options(
                                    ZitadelResourceUrl.of("http://mcp.example.com"),
                                )
                            } else {
                                options()
                            }
                        when (name) {
                            "metadataUrl" -> config.metadataUrl("https://other.example/x")
                            "bodyLimit" -> config.bodyLimit(1)
                            "callers" -> config.callers()
                            "origins" -> config.origins("not an origin")
                        }
                        mcp.endpoint(todos(), config)
                    },
                )
            }
        }
    }

    class ACustomListOfAudiencesReplacesTheAddress {
        private val mcp = McpFixture()

        @Test
        fun acceptsOnlyTheConfiguredAudiences() {
            for (row in table(',', "other,$URL,401", "other,other,200", ",$URL,200")) {
                val listed = row[0]
                val audiences: List<ZitadelAudience> =
                    if (listed == null) emptyList() else listOf(ZitadelAudience.of(listed))
                val endpoint = mcp.endpoint(todos(), options().audiences(audiences))
                val request =
                    mcp.request(
                        "tools/call",
                        call("plain"),
                        mapOf("sub" to "user-1", "aud" to row[1]),
                    )
                assertEquals(row[2].orEmpty().toInt(), endpoint.handle(request).status)
            }
        }
    }

    class DiscoveryDocumentsAndHosts {
        private val mcp = McpFixture()

        private fun status(resourceUrl: String, host: String): Int {
            val config = ZitadelMcpEndpoint.options(ZitadelResourceUrl.of(resourceUrl))
            val request =
                ZitadelHttpRequest.of("POST", ZitadelResourceUrl.of(resourceUrl).value)
                    .withHeader("host", host)
                    .withBody(message("tools/list", emptyMap<String, Any>()))
            return mcp.endpoint(todos(), config).handle(request).status
        }

        @Test
        fun servesItsMetadataWithTheScopesOfTheRules() {
            val response =
                mcp.endpoint(todos(), options())
                    .handle(
                        ZitadelHttpRequest.get(
                            "https://mcp.example.com/.well-known/oauth-protected-resource/mcp",
                        ),
                    )
            val document = Json.`object`(response.text())
            assertEquals(URL, document["resource"])
            assertEquals(listOf("todos:delete"), document["scopes_supported"])
        }

        @Test
        fun refusesAnotherHostAndPassesAGetWithoutATokenToTheServer() {
            val endpoint = mcp.endpoint(todos(), options())
            val request =
                mcp.request("ping", emptyMap<String, Any>(), null)
                    .withHeader("host", "evil.example")
            assertEquals(421, endpoint.handle(request).status)
            assertEquals(200, endpoint.handle(bare("GET", mcp, null)).status)
        }

        @Test
        fun servesAResourceToTheHost() {
            val rows =
                table(
                    ',',
                    "https://mcp.example.com/mcp,mcp.example.com:443,200",
                    "https://mcp.example.com:443/mcp,mcp.example.com,200",
                    "http://localhost:80/mcp,localhost,200",
                    "http://[::1]:80/mcp,[::1],200",
                    "http://[::1]/mcp,[::1]:80,200",
                    "https://mcp.example.com/mcp,mcp.example.com:80,421",
                    "https://mcp.example.com/mcp,mcp.example.com:8443,421",
                )
            for (row in rows) {
                assertEquals(row[2].orEmpty().toInt(), status(row[0].orEmpty(), row[1].orEmpty()))
            }
        }

        @Test
        fun takesATokenForThePortlessFormOfAnAddressWithTheDefaultPort() {
            val config =
                ZitadelMcpEndpoint.options(ZitadelResourceUrl.of("https://mcp.example.com:443/mcp"))
            val response =
                mcp.endpoint(todos(), config)
                    .handle(mcp.request("ping", emptyMap<String, Any>(), CLAIMS))
            assertEquals(200, response.status)
        }

        @Test
        fun takesAConfiguredHostWithTheDefaultPort() {
            val endpoint = mcp.endpoint(todos(), options().hosts("Other.example:443"))
            val request =
                mcp.request("tools/list", emptyMap<String, Any>(), null)
                    .withHeader("host", "other.example")
            assertEquals(200, endpoint.handle(request).status)
        }
    }

    class Gate {
        private val mcp = McpFixture()
        private val server = todos()
        private val endpoint = mcp.endpoint(server, options())

        private fun send(
            method: String,
            params: Any?,
            claims: Map<String, Any?>?,
        ): ZitadelHttpResponse = endpoint.handle(mcp.request(method, params, claims))

        @Test
        fun letsAnybodyListAndCallPublicTools() {
            assertEquals(200, send("tools/list", emptyMap<String, Any>(), null).status)
            assertTrue(send("tools/call", call("open"), null).text().contains("nobody"))
        }

        @Test
        fun givesTheToolItsCaller() {
            assertTrue(send("tools/call", call("plain"), CLAIMS).text().contains("user-1"))
        }

        @Test
        fun answers() {
            val rows =
                table(
                    '|',
                    "plain||{}|401",
                    "unknown||{}|401",
                    "unknown|{}|{}|403",
                    "admin|{}|{}|403",
                    "admin|{\"urn:zitadel:iam:org:project:roles\":{\"admin\":{\"t\":\"x\"}}," +
                        "\"urn:zitadel:iam:user:resourceowner:id\":\"t\"}|{}|403",
                    "admin|{\"urn:zitadel:iam:org:project:roles\":{\"admin\":{\"t\":\"x\"},\"owner\":{\"t\":\"x\"}}," +
                        "\"urn:zitadel:iam:user:resourceowner:id\":\"t\"}|{}|200",
                    "scoped|{}|{}|403",
                    "scoped|{\"scope\":\"todos:delete\"}|{}|200",
                    "own_team|{\"urn:zitadel:iam:user:resourceowner:id\":\"t\"}|{\"team_id\":\"other\"}|403",
                    "own_team|{\"urn:zitadel:iam:user:resourceowner:id\":\"t\"}|{\"team_id\":\"t\"}|200",
                    "strong|{}|{}|401",
                    "strong|{\"amr\":[\"mfa\"]}|{}|200",
                    "broken|{}|{}|500",
                    "plain|{\"sub\":\"s\",\"client_id\":\"s\"}|{}|403",
                    "plain|{\"aud\":\"other\"}|{}|401",
                )
            for (row in rows) {
                val response =
                    Gate()
                        .send(
                            "tools/call",
                            mapOf("name" to row[0], "arguments" to Json.`object`(row[2].orEmpty())),
                            row[1]?.let { Json.`object`(it) },
                        )
                assertEquals(row[3].orEmpty().toInt(), response.status, response.text())
            }
        }

        @Test
        fun namesTheMissingScopeAndTheNeededLoginInTheChallenge() {
            val scoped =
                assertNotNull(send("tools/call", call("scoped"), null).header("www-authenticate"))
            assertTrue(scoped.contains("scope=\"todos:delete\""), scoped)
            val strong =
                assertNotNull(send("tools/call", call("strong"), CLAIMS).header("www-authenticate"))
            assertTrue(strong.contains("error=\"insufficient_user_authentication\""), strong)
            assertTrue(strong.contains("acr_values=\"mfa\""), strong)
            assertNull(send("tools/call", call("admin"), CLAIMS).header("www-authenticate"))
        }

        @Test
        fun takesNineteenSubscriptionsOfOneCall() {
            val params =
                mapOf(
                    "notifications" to
                        mapOf("resourceSubscriptions" to (0 until 19).map { "todo://$it" }),
                )
            assertEquals(200, send("subscriptions/listen", params, CLAIMS).status)
        }

        @Test
        fun refusesTwentySubscriptionsOfOneCall() {
            val params =
                mapOf(
                    "notifications" to
                        mapOf("resourceSubscriptions" to (0 until 20).map { "todo://$it" }),
                )
            assertEquals(400, send("subscriptions/listen", params, CLAIMS).status)
        }

        @Test
        fun refusesATeamArgumentInAnotherLetterCase() {
            val arguments = mapOf("team_id" to "t", "Team_id" to "t")
            val request = mapOf("name" to "own_team", "arguments" to arguments)
            val owner = mapOf("urn:zitadel:iam:user:resourceowner:id" to "t")
            assertEquals(400, send("tools/call", request, owner).status)
        }

        @Test
        fun refusesByAnEmptyBody() {
            for (row in
                table('|', "plain||401", "scoped|{}|403", "plain|{\"aud\":\"other\"}|401")) {
                val response =
                    Gate()
                        .send(
                            "tools/call",
                            call(row[0].orEmpty()),
                            row[1]?.let { Json.`object`(it) },
                        )
                assertEquals(row[2].orEmpty().toInt(), response.status)
                assertEquals("", response.text())
            }
        }

        @Test
        fun appliesTheRuleOfAResource() {
            assertEquals(
                403,
                send("resources/read", mapOf("uri" to "todo://archive"), CLAIMS).status,
            )
        }

        @Test
        fun refusesAnUnknownMethodThatNamesAnEntry() {
            assertEquals(403, send("tools/run", call("plain"), CLAIMS).status)
        }

        @Test
        fun refusesABatch() {
            val request =
                post("[" + message("ping", emptyMap<String, Any>()) + "]")
                    .withHeader("authorization", "Bearer " + mcp.token(CLAIMS))
            assertEquals(400, endpoint.handle(request).status)
        }

        @Test
        fun refusesTheBody() {
            for (row in
                table('|', "{\"method\":\"ping\",\"method\":\"tools/call\"}|400", "[]|400")) {
                assertEquals(
                    row[1].orEmpty().toInt(),
                    endpoint.handle(post(row[0].orEmpty())).status,
                )
            }
        }

        @Test
        fun refusesABodyOverTheLimit() {
            val small = mcp.endpoint(todos(), options().bodyLimit(64 * 1024))
            val body = "{\"a\":\"" + "x".repeat(70_000) + "\"}"
            assertEquals(413, small.handle(post(body)).status)
        }

        @Test
        fun refusesATokenThatIsBoundToAKeyWithoutAChecker() {
            val request = bare("GET", mcp, mapOf("cnf" to mapOf("jkt" to "x")))
            assertEquals(401, endpoint.handle(request).status)
        }

        @Test
        fun asksEveryChecker() {
            val seen = ArrayList<Any?>()
            val checker =
                object : ZitadelProofChecker {
                    override fun check(
                        request: ZitadelHttpRequest,
                        claims: ZitadelClaims,
                    ): Map<String, String> {
                        seen.add(claims.values["sub"])
                        throw ZitadelAuthException(ZitadelErrorCode.PROOF_INVALID)
                    }
                }
            val checked = mcp.endpoint(todos(), options().proofs(checker))
            assertEquals(401, checked.handle(bare("GET", mcp, CLAIMS)).status)
            assertEquals<List<Any?>>(listOf("user-1"), seen)
        }

        @Test
        fun answersFromAServerThatRejectsTheOldProtocol() {
            val inner = todos()
            val modern = ZitadelMcpEndpoint.Handler { request, principal ->
                if (request.text().contains("protocolVersion")) {
                    inner.handle(request, principal)
                } else {
                    ZitadelHttpResponse.of(400)
                }
            }
            val response =
                mcp.endpoint(modern, options())
                    .handle(mcp.request("tools/call", call("plain"), CLAIMS))
            assertNotEquals(503, response.status)
        }

        @Test
        fun givesTheToolNoRolesWithoutATeam() {
            for (dialect in listOf("v4", "v5")) {
                val config = options()
                if (dialect == "v5") {
                    config.verifier(
                        ZitadelTokenVerifier { token, _ ->
                            ZitadelV5Dialect()
                                .principal(
                                    ZitadelClaims(
                                        mapOf(
                                            "sub" to "u",
                                            "sid" to "s",
                                            "roles" to listOf("admin"),
                                        ),
                                    ),
                                    token,
                                )
                        },
                    )
                }
                val server = todos()
                mcp.endpoint(server, config)
                    .handle(
                        mcp.request(
                            "ping",
                            emptyMap<String, Any>(),
                            mapOf(
                                "urn:zitadel:iam:org:project:roles" to
                                    mapOf("admin" to mapOf("t" to "x")),
                            ),
                        ),
                    )
                val principal = checkNotNull(server.principals[0])
                assertFalse(principal.holds(ZitadelRole.of("admin"), principal.team))
            }
        }

        @Test
        fun refusesABoundTokenWhenNoCheckerBindsKeys() {
            val checker =
                object : ZitadelProofChecker {
                    override fun check(
                        request: ZitadelHttpRequest,
                        claims: ZitadelClaims,
                    ): Map<String, String> = emptyMap()
                }
            val checked = mcp.endpoint(todos(), options().proofs(checker))
            val claims = linkedMapOf<String, Any?>("cnf" to null)
            assertEquals(
                401,
                checked.handle(mcp.request("tools/call", call("plain"), claims)).status,
            )
        }

        @Test
        fun returnsOnlyAPrincipalThatTheGateWrote() {
            send("tools/call", call("open"), null)
            send("tools/call", call("plain"), CLAIMS)
            assertNull(server.principals[server.principals.size - 2])
            assertEquals(
                "user-1",
                checkNotNull(server.principals[server.principals.size - 1]).id.value,
            )
        }
    }

    class AResourceAddressMustBeInNormalForm {
        private val mcp = McpFixture()

        @Test
        fun appliesEveryRuleOfBothFormsOfAUri() {
            val response =
                mcp.endpoint(todos(), options())
                    .handle(
                        mcp.request("resources/read", mapOf("uri" to "todo://arch\tive"), CLAIMS),
                    )
            assertEquals(403, response.status)
        }

        @Test
        fun refusesAUriThatIsNotWrittenAsItIsServed() {
            val uris =
                listOf(
                    "https://files.example/public/../secret",
                    "https://files.example/public/%2e%2e/secret",
                )
            for (uri in uris) {
                val endpoint = mcp.endpoint(hard(), options())
                for (method in listOf("resources/read", "resources/subscribe")) {
                    assertEquals(
                        403,
                        endpoint.handle(mcp.request(method, mapOf("uri" to uri), CLAIMS)).status,
                    )
                }
            }
        }
    }

    class TheRulesAreReadOnceAndAgainAfterAChange {
        private val mcp = McpFixture()

        @Test
        fun listsTheRulesAsTheCallerWhenTheyDifferPerCaller() {
            val server = todos()
            mcp.endpoint(server, options().rulesPerRequest(true))
                .handle(mcp.request("tools/call", call("plain"), mapOf("client_id" to "agent")))
            assertEquals(
                listOf("agent", "agent", "agent", "agent", "agent"),
                server.principals.map { checkNotNull(checkNotNull(it).clientId).value },
            )
        }

        @Test
        fun readsTheRulesAgainAfterListChanged() {
            val lists = AtomicInteger()
            var announce = false
            val server = Server().tool("a", null)
            val counting = ZitadelMcpEndpoint.Handler { request, principal ->
                if (request.text().contains("tools/list")) {
                    lists.incrementAndGet()
                }
                if (announce && request.text().contains("tools/call")) {
                    ZitadelHttpResponse.of(
                            200,
                            "data: {\"method\":\"notifications/tools/list_changed\"}\n\n",
                        )
                        .withHeader("content-type", "text/event-stream")
                } else {
                    server.handle(request, principal)
                }
            }
            val endpoint = mcp.endpoint(counting, options())
            val request = mcp.request("tools/call", call("a"), CLAIMS)
            endpoint.handle(request)
            endpoint.handle(request)
            val once = lists.get()
            announce = true
            endpoint.handle(request)
            endpoint.handle(request)
            assertEquals(once * 2, lists.get())
        }
    }

    class SubscriptionsAndCallersWithoutAToken {
        @Test
        fun appliesTheRuleOfEachResource() {
            for (row in
                table('|', "[\"todo://archive\"]|403", "[\"nothing://x\"]|403", "[1]|400")) {
                val mcp = McpFixture()
                val params =
                    mapOf(
                        "notifications" to
                            mapOf("resourceSubscriptions" to Json.parse(row[0].orEmpty())),
                    )
                val request = mcp.request("subscriptions/listen", params, CLAIMS)
                val response = mcp.endpoint(todos(), options()).handle(request)
                assertEquals(row[1].orEmpty().toInt(), response.status)
            }
        }
    }

    class MCPCases {
        private val mcp = McpFixture()

        private fun meta(rule: Any?): Map<String, Any?>? =
            if (rule == null || (rule is Map<*, *> && rule.isEmpty())) {
                null
            } else {
                mapOf(ZitadelPolicy.ACCESS_KEY to rule)
            }

        private fun endpoint(): ZitadelMcpEndpoint {
            val server = Server()
            Json.map(Json.parse(MCP_RULES)).forEach { (name, rule) ->
                server.tool(name, rule?.let { mapOf(ZitadelPolicy.ACCESS_KEY to it) })
            }
            val malformed = Json.list(Json.parse(MCP_MALFORMED_RULES))
            for (i in malformed.indices) {
                server.tool("malformed$i", mapOf(ZitadelPolicy.ACCESS_KEY to malformed[i]))
            }
            Json.map(Json.parse(MCP_RESOURCES)).forEach { (uri, rule) ->
                server.resource(uri, meta(rule))
            }
            Json.map(Json.parse(MCP_RESOURCE_TEMPLATES)).forEach { (uri, rule) ->
                server.template(uri, meta(rule))
            }
            Json.map(Json.parse(MCP_PROMPTS)).forEach { (name, rule) ->
                server.prompt(name, meta(rule))
            }
            return mcp.endpoint(server, options().bodyLimit(65_536))
        }

        private fun signed(request: ZitadelHttpRequest, caller: String?): ZitadelHttpRequest {
            if (caller == null) {
                return request
            }
            val fields = Json.map(Json.map(Json.parse(MCP_CALLERS))[caller])
            val user =
                ZitadelFakeUser(
                    caller,
                    checkNotNull(fields["team"] as? String),
                    Json.texts(fields["roles"]),
                    Json.texts(fields["scopes"]),
                    fields["mfa"] == true,
                )
            return request.withHeader("authorization", "Bearer " + mcp.issuer.token(user, URL))
        }

        @Test
        fun answersAsTheSharedCases() {
            val gate = endpoint()
            val failures = ArrayList<String>()
            for (one in Json.list(Json.parse(MCP_CASES))) {
                val c = Json.map(one)
                val base64 = c["requestBase64"] as? String
                val request =
                    if (base64 != null) {
                        post("").withBody(Base64.getDecoder().decode(base64))
                    } else {
                        post("").withBody((c["request"] as? String) ?: Json.write(c["body"]))
                    }
                val response = gate.handle(signed(request, c["caller"] as? String))
                val seen = response.header("www-authenticate").toString() + response.text()
                val expected = c["contains"] as? String
                val matched =
                    response.status.toLong() == (c["status"] as? Number)?.toLong() &&
                        (expected == null || seen.contains(expected))
                if (!matched) {
                    failures.add("${c["name"]} as ${c["caller"]}: ${response.status} $seen")
                }
            }
            assertEquals(emptyList<String>(), failures)
        }

        @Test
        fun answersTheBrokenRulesWith500() {
            val gate = endpoint()
            for (i in Json.list(Json.parse(MCP_MALFORMED_RULES)).indices) {
                val request = signed(post(message("tools/call", call("malformed$i"))), "boss")
                assertEquals(500, gate.handle(request).status, "malformed$i")
            }
        }
    }

    class ACustomDeciderAnswersTheRolesAndScopesOfACall {
        private fun invoke(mcp: McpFixture, name: String): ZitadelHttpResponse {
            val server =
                McpFixture.Server()
                    .tool("admin", ZitadelPolicy.ofRoles("admin"))
                    .tool("scoped", ZitadelPolicy.ofScopes("todos:delete"))
            return mcp.endpoint(server, McpFixture.options())
                .handle(mcp.asAda("tools/call", mapOf("name" to name)))
        }

        @Test
        fun refusesARoleTheDeciderDenies() {
            assertEquals(403, invoke(McpFixture(Denying("role", "admin")), "admin").status)
        }

        @Test
        fun refusesAScopeTheDeciderDenies() {
            assertEquals(403, invoke(McpFixture(Denying("scope", "todos:delete")), "scoped").status)
        }

        @Test
        fun answersATemporaryErrorOfTheDeciderAsTheGuardsDo() {
            val failing = Failing("role", ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE))
            assertEquals(503, invoke(McpFixture(failing), "admin").status)
        }

        @Test
        fun refusesWhenTheDeciderFailsWithAnErrorThatIsNotTemporary() {
            val failing = Failing("scope", IllegalStateException("broken"))
            assertEquals(403, invoke(McpFixture(failing), "scoped").status)
        }
    }

    class SharedSessionCases {
        @Test
        fun keepTheOwnerOfASession() {
            for (one in Json.list(Json.parse(MCP_GATE_SESSIONS))) {
                val c = Json.map(one)
                val shared = Shared()
                val gate = shared.mcp.endpoint(sessionful(Server().tool("plain", null)), options())
                shared.send(
                    gate,
                    c["opener"] as? String,
                    "POST",
                    message("initialize", emptyMap<String, Any>()),
                    null,
                )
                for (step in Json.list(c["requests"]).map { Json.map(it) }) {
                    val rpc = checkNotNull(step["method"] as? String)
                    val params: Any =
                        if (rpc == "tools/call") call("plain") else emptyMap<String, Any>()
                    val response =
                        shared.send(
                            gate,
                            step["caller"] as? String,
                            "POST",
                            message(rpc, params),
                            "s1",
                        )
                    assertEquals(number(step["status"]), response.status, "${c["name"]} $step")
                }
            }
        }
    }

    private class Shared {
        val mcp = McpFixture()

        fun send(
            endpoint: ZitadelMcpEndpoint,
            caller: String?,
            method: String,
            body: String?,
            session: String?,
        ): ZitadelHttpResponse {
            var request = ZitadelHttpRequest.of(method, URL).withHeader("host", "mcp.example.com")
            if (body != null) {
                request = request.withBody(body)
            }
            if (session != null) {
                request = request.withHeader("mcp-session-id", session)
            }
            if (caller != null) {
                val fields = Json.map(Json.map(Json.parse(MCP_GATE_CALLERS))[caller])
                val user =
                    ZitadelFakeUser(
                        caller,
                        checkNotNull(fields["team"] as? String),
                        Json.texts(fields["roles"]),
                        Json.texts(fields["scopes"]),
                        false,
                    )
                request =
                    request.withHeader("authorization", "Bearer " + mcp.issuer.token(user, URL))
            }
            return endpoint.handle(request)
        }
    }

    class SharedURICases {
        @Test
        fun readResourceAddressesAsShared() {
            val shared = Shared()
            val uris = Json.map(Json.parse(MCP_GATE_URIS))
            val server = Server()
            Json.map(uris["resources"]).forEach { (uri, rule) ->
                server.resource(uri, rule?.let { mapOf(ZitadelPolicy.ACCESS_KEY to it) })
            }
            Json.texts(uris["templates"]).forEach { uri -> server.template(uri, null) }
            val gate = shared.mcp.endpoint(server, options())
            val failures = ArrayList<String>()
            for (one in Json.list(uris["cases"])) {
                val c = Json.map(one)
                val response =
                    shared.send(
                        gate,
                        c["caller"] as? String,
                        "POST",
                        message("resources/read", mapOf("uri" to c["uri"])),
                        null,
                    )
                if (response.status != number(c["status"])) {
                    failures.add("$c got ${response.status}")
                }
            }
            assertEquals(emptyList<String>(), failures)
        }
    }

    class SharedAddressCases {
        @Test
        fun answerThePreflightsAsShared() {
            val mcp = McpFixture()
            for (one in Json.list(Json.parse(MCP_GATE_ADDRESSES))) {
                val c = Json.map(one)
                val resource = checkNotNull(c["resource"] as? String)
                val gate =
                    mcp.endpoint(
                        Server(),
                        ZitadelMcpEndpoint.options(ZitadelResourceUrl.of(resource))
                            .origins(*Json.texts(c["allowed"]).toTypedArray()),
                    )
                val response =
                    gate.handle(
                        ZitadelHttpRequest.of("OPTIONS", resource)
                            .withHeader("host", c["host"] as? String)
                            .withHeader("origin", c["origin"] as? String)
                            .withHeader("access-control-request-method", "POST"),
                    )
                assertEquals(number(c["status"]), response.status, "$c")
            }
        }
    }

    class ATemplateDoesNotBypassTheRuleOfAResource {
        private val mcp = McpFixture()

        private fun read(
            server: ZitadelMcpEndpoint.Handler,
            method: String,
            uri: String,
            claims: Map<String, Any?>?,
        ): Int =
            mcp.endpoint(server, options())
                .handle(mcp.request(method, mapOf("uri" to uri), claims))
                .status

        @Test
        fun appliesTheRuleOfTheTemplateThatMatches() {
            for (uri in listOf("note://payroll?x", "note://payroll#x")) {
                assertEquals(401, read(hard(), "resources/read", uri, null))
                assertEquals(403, read(hard(), "resources/read", uri, CLAIMS))
            }
        }

        @Test
        fun doesNotLetAnAddressStepAroundTheRuleOfOneResource() {
            val uris =
                listOf(
                    "https://files.example./admin",
                    "https://user@files.example/admin",
                    "https://user:pw@files.example/admin",
                    "https://files.example:443/admin",
                    "https://u%2Fx@files.example.:443/admin",
                    "note://files.example./admin",
                    "note://user@files.example/admin",
                    "note://user:pw@files.example./admin",
                )
            for (uri in uris) {
                for (method in listOf("resources/read", "resources/subscribe")) {
                    assertEquals(401, read(exact(), method, uri, null), method)
                    assertEquals(403, read(exact(), method, uri, CLAIMS), method)
                }
            }
        }

        @Test
        fun stillServesByTheTemplate() {
            val uris =
                listOf(
                    "https://other.example./admin",
                    "https://user@files.example/open",
                    "note://other.example/admin",
                )
            for (uri in uris) {
                assertEquals(200, read(exact(), "resources/read", uri, null))
            }
        }

        @Test
        fun doesNotReadTheAdminResourceAs() {
            val uris =
                listOf(
                    "note://vault",
                    "note://va\nult",
                    "note://vault?x",
                    "note://vault/",
                    "note://vault//",
                    "note://vault#x",
                    "note://x/../vault",
                    "note://vault/.",
                    "note:////vault",
                    "note://a//b",
                    "note://%76ault",
                    "note://./vault",
                    "note://../vault",
                    "note://%2E/vault",
                    "NOTE://vault",
                )
            for (uri in uris) {
                assertEquals(403, read(notes(), "resources/read", uri, CLAIMS))
            }
        }

        @Test
        fun readsAnotherResourceOfTheTemplate() {
            assertEquals(200, read(notes(), "resources/read", "note://shelf/1?page=2", CLAIMS))
        }

        @Test
        fun doesNotReadAnAdminResourceByTheEncodedAddress() {
            for (uri in listOf("note://x/a%20b", "note://x/%C3%A9", "note://x/%c3%a9")) {
                assertEquals(403, read(notes(), "resources/read", uri, CLAIMS))
            }
        }

        @Test
        fun appliesATemplateToWhatTheServerRoutesToIt() {
            val server = Server().template("open://{id}", null)
            val matched = mcp.request("resources/read", mapOf("uri" to "open://a?b"), CLAIMS)
            assertEquals(200, mcp.endpoint(server, options()).handle(matched).status)
            val request = mcp.request("resources/read", mapOf("uri" to "open://a/b"), CLAIMS)
            assertEquals(403, mcp.endpoint(server, options()).handle(request).status)
            val routed =
                mcp.endpoint(
                    server,
                    options().resourceTemplates { _: String ->
                        { uri: String -> uri.startsWith("open://") }
                    },
                )
            assertEquals(200, routed.handle(request).status)
        }
    }

    class TheNamedEntryIsTheOneThatIsChecked {
        private val mcp = McpFixture()

        @Test
        fun doesNotLetParamsRefReplaceTheNamedEntry() {
            val endpoint = mcp.endpoint(hard(), options())
            val ref = mapOf("type" to "ref/prompt", "name" to "ask")
            val tool = mcp.request("tools/call", mapOf("name" to "admin", "ref" to ref), CLAIMS)
            assertEquals(403, endpoint.handle(tool).status)
            val resource =
                mcp.request("resources/read", mapOf("uri" to "note://x", "ref" to ref), CLAIMS)
            assertEquals(403, endpoint.handle(resource).status)
        }

        @Test
        fun refusesArgumentsInAnotherLetterCase() {
            for (arguments in listOf("{\"City\":{}}", "{\"city\":{\"ZIP\":\"1\"}}")) {
                val request =
                    mcp.request(
                        "tools/call",
                        mapOf("name" to "typed", "arguments" to Json.`object`(arguments)),
                        CLAIMS,
                    )
                assertEquals(400, mcp.endpoint(notes(), options()).handle(request).status)
            }
        }
    }

    class AnotherSiteIsRefused {
        private val mcp = McpFixture()

        private fun list(config: ZitadelMcpEndpoint.Options, origin: String): ZitadelHttpResponse =
            mcp.endpoint(hard(), config)
                .handle(
                    mcp.request("tools/list", emptyMap<String, Any>(), null)
                        .withHeader("origin", origin),
                )

        private fun preflight(origin: String): ZitadelHttpRequest =
            ZitadelHttpRequest.of("OPTIONS", URL)
                .withHeader("host", "mcp.example.com")
                .withHeader("origin", origin)
                .withHeader("access-control-request-method", "POST")

        @Test
        fun refusesTheOrigin() {
            val origins =
                listOf(
                    "https://evil.example",
                    "null",
                    "http://mcp.example.com",
                    "https://mcp.example.com:8443",
                    "https://user@mcp.example.com",
                    "https://mcp.example.com/path",
                    "https://mcp.example.com/",
                )
            for (origin in origins) {
                assertEquals(403, list(options(), origin).status)
            }
        }

        @Test
        fun takesItsOwnOriginAndTheConfiguredOnes() {
            assertEquals(200, list(options(), OWN).status)
            for (one in listOf("https://app.example", OWN)) {
                val answer = list(options().origins("https://app.example"), one)
                assertEquals(200, answer.status)
                assertEquals(one, answer.header("access-control-allow-origin"))
            }
        }

        @Test
        fun takesTheConfiguredOrigin() {
            val rows =
                table(
                    ',',
                    "https://app.example:443,https://app.example",
                    "https://app.example,https://app.example:443",
                    "http://app.example:80,http://app.example",
                    ",https://mcp.example.com:443",
                )
            for (row in rows) {
                val config = row[0]?.let { options().origins(it) } ?: options()
                val answer = list(config, row[1].orEmpty())
                assertEquals(200, answer.status)
                assertEquals(row[1], answer.header("access-control-allow-origin"))
            }
        }

        @Test
        fun allowsTheParameterHeadersThatTheBrowserAsksForAndNoOthers() {
            val request =
                preflight(OWN)
                    .withHeader(
                        "access-control-request-headers",
                        "content-type, mcp-param-region, x-evil, Mcp-Param-Tenant-Id, mcp-param-, mcp-param-a b",
                    )
            val answer = mcp.endpoint(Server(), options()).handle(request)
            assertEquals(
                "Authorization, Content-Type, Accept, DPoP, Last-Event-ID, Mcp-Session-Id, " +
                    "Mcp-Protocol-Version, Mcp-Method, Mcp-Name, mcp-param-region, Mcp-Param-Tenant-Id",
                answer.header("access-control-allow-headers"),
            )
        }

        @Test
        fun answersThePreflightOfAnAllowedOriginItselfWithoutAToken() {
            val server = Server()
            val endpoint = mcp.endpoint(server, options())
            val answer = endpoint.handle(preflight(OWN))
            assertEquals(204, answer.status)
            assertEquals(OWN, answer.header("access-control-allow-origin"))
            assertEquals("GET, POST, DELETE", answer.header("access-control-allow-methods"))
            assertEquals("600", answer.header("access-control-max-age"))
            assertEquals("Origin", answer.header("vary"))
            assertEquals(403, endpoint.handle(preflight("https://evil.example")).status)
            assertEquals(emptyList<ZitadelHttpRequest>(), server.seen)
        }

        @Test
        fun letsABrowserOfAnAllowedOriginReadTheAnswer() {
            for (row in table(',', "tools/list,200", "logging/setLevel,401")) {
                val request =
                    mcp.request(row[0].orEmpty(), emptyMap<String, Any>(), null)
                        .withHeader("origin", "https://app.example")
                val response =
                    mcp.endpoint(hard(), options().origins("https://app.example")).handle(request)
                assertEquals(row[1].orEmpty().toInt(), response.status)
                assertEquals("https://app.example", response.header("access-control-allow-origin"))
                assertEquals(
                    "Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce",
                    response.header("access-control-expose-headers"),
                )
                assertTrue(assertNotNull(response.header("vary")).contains("Origin"))
            }
        }
    }

    class TheChallengeNamesTheScopes {
        private val mcp = McpFixture()

        private fun challenge(
            config: ZitadelMcpEndpoint.Options,
            method: String,
            name: String?,
            audience: String?,
        ): String? {
            val params: Any = if (name == null) emptyMap<String, Any>() else call(name)
            val claims = audience?.let { mapOf("aud" to it) }
            val response = mcp.endpoint(hard(), config).handle(mcp.request(method, params, claims))
            assertEquals(401, response.status)
            return response.header("www-authenticate")
        }

        @Test
        fun namesTheScopesOfTheEndpoint() {
            val rows =
                table(
                    ',',
                    "logging/setLevel,,",
                    "tools/call,plain,",
                    "tools/call,scoped,",
                    "tools/call,plain,other",
                )
            for (row in rows) {
                val config = options().scopes(listOf(ZitadelScope.of("mcp")))
                val found = assertNotNull(challenge(config, row[0].orEmpty(), row[1], row[2]))
                assertTrue(found.contains("scope=\"mcp"), found)
            }
        }

        @Test
        fun namesTheScopesOfTheRules() {
            val rows =
                table(',', "logging/setLevel,,", "tools/call,plain,", "tools/call,plain,other")
            for (row in rows) {
                val found = assertNotNull(challenge(options(), row[0].orEmpty(), row[1], row[2]))
                assertTrue(found.contains("scope=\"todos:delete\""), found)
            }
        }
    }

    class ATemporaryErrorOfTheDeciderDoesNotClaimASession {
        private class FailsOnce : ZitadelDecider {
            private var failed = false

            override fun answers(): Set<String> = setOf("scope")

            override fun decide(questions: List<ZitadelQuestion>): List<ZitadelAnswer> {
                if (!failed) {
                    failed = true
                    throw ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE)
                }
                return questions.map { ZitadelAnswer(true, null) }
            }
        }

        private val mcp = McpFixture(FailsOnce())
        private val endpoint =
            mcp.endpoint(
                sessionful(ZitadelMcpEndpoint.Handler { _, _ -> ZitadelHttpResponse.of(200) }),
                options().scopes(listOf(ZitadelScope.of("todos:delete"))),
            )

        @Test
        fun answersTheTemporaryErrorInsteadOfContinuingWithAnAnonymousSession() {
            endpoint.handle(mcp.request("initialize", emptyMap<String, Any>(), null))
            val request =
                mcp.asAda("ping", emptyMap<String, Any>()).withHeader("mcp-session-id", "s1")
            assertEquals(503, endpoint.handle(request).status)
        }
    }

    class ASessionBelongsToOneCaller {
        private val mcp = McpFixture()
        private val endpoint =
            mcp.endpoint(
                sessionful(ZitadelMcpEndpoint.Handler { _, _ -> ZitadelHttpResponse.of(200) }),
                options(),
            )

        private fun ping(claims: Map<String, Any?>?): Int =
            endpoint
                .handle(
                    mcp.request("ping", emptyMap<String, Any>(), claims)
                        .withHeader("mcp-session-id", "s1"),
                )
                .status

        private fun initialize(claims: Map<String, Any?>?): Int =
            endpoint.handle(mcp.request("initialize", emptyMap<String, Any>(), claims)).status

        private fun claimsOf(subject: String): Map<String, Any?> = mapOf("sub" to subject)

        private fun checkSessionOwner(method: String) {
            initialize(claimsOf("alice"))
            val use: (Map<String, Any?>?) -> Int = { claims ->
                endpoint.handle(bare(method, mcp, claims).withHeader("mcp-session-id", "s1")).status
            }
            assertEquals(200, use(claimsOf("alice")))
            assertEquals(404, use(claimsOf("bob")))
            val other = bare(method, mcp, claimsOf("alice")).withHeader("mcp-session-id", "other")
            assertEquals(404, endpoint.handle(other).status)
            assertEquals(404, use(null))
        }

        @Test
        fun refusesACallerWithOtherRightsOrTeamWith404() {
            val alice = claimsOf("alice")
            assertEquals(200, initialize(alice + McpFixture.TEAM + McpFixture.ADMIN))
            assertEquals(200, ping(alice + McpFixture.TEAM + McpFixture.ADMIN))
            assertEquals(404, ping(alice + McpFixture.TEAM))
            assertEquals(
                404,
                ping(
                    alice +
                        McpFixture.ADMIN +
                        mapOf("urn:zitadel:iam:user:resourceowner:id" to "other"),
                ),
            )
        }

        @Test
        fun refusesAnUnknownSessionWith404WhateverTheCaller() {
            val request =
                mcp.request("ping", emptyMap<String, Any>(), claimsOf("alice"))
                    .withHeader("mcp-session-id", "never")
            assertEquals(404, endpoint.handle(request).status)
        }

        @Test
        fun refusesAnotherClientOfTheSameUser() {
            val first = mapOf("sub" to "alice", "client_id" to "first")
            val second = mapOf("sub" to "alice", "client_id" to "second")
            assertEquals(200, initialize(first))
            assertEquals(200, ping(first))
            assertEquals(404, ping(second))
            assertEquals(200, ping(first))
        }

        @Test
        fun refusesASessionWhenTheCacheFails() {
            val cache = ZitadelMemoryCache(100, mcp.clock)
            val failing =
                object : ZitadelCache {
                    private fun check(key: String) {
                        if (key.contains("session")) {
                            throw IllegalStateException("down")
                        }
                    }

                    override fun get(key: String): String? {
                        check(key)
                        return cache.get(key)
                    }

                    override fun put(key: String, value: String, lifeSeconds: Long) {
                        check(key)
                        cache.put(key, value, lifeSeconds)
                    }

                    override fun addIfAbsent(key: String, lifeSeconds: Long): Boolean =
                        cache.addIfAbsent(key, lifeSeconds)

                    override fun addWithinLimit(
                        key: String,
                        lifeSeconds: Long,
                        quota: ZitadelQuota,
                    ): ZitadelAddOutcome = cache.addWithinLimit(key, lifeSeconds, quota)
                }
            val auth =
                ZitadelAuth(
                    ZitadelAuthConfig.builder().issuer(mcp.issuer.issuer()).clientId("app").build(),
                    ZitadelAuthOptions.builder()
                        .http(mcp.issuer)
                        .clock(mcp.clock)
                        .cache(failing)
                        .build(),
                )
            val gate =
                ZitadelMcpEndpoint(
                    auth,
                    sessionful(ZitadelMcpEndpoint.Handler { _, _ -> ZitadelHttpResponse.of(200) }),
                    options(),
                )
            assertEquals(503, gate.handle(bare("GET", mcp, CLAIMS)).status)
            assertEquals(
                503,
                gate.handle(bare("GET", mcp, CLAIMS).withHeader("mcp-session-id", "s1")).status,
            )
        }

        @Test
        fun givesASessionToItsUserOnly() {
            for (method in listOf("GET", "DELETE")) {
                ASessionBelongsToOneCaller().checkSessionOwner(method)
            }
        }

        @Test
        fun hidesTheSessionOfAUserFromACallerWithoutAToken() {
            initialize(claimsOf("alice"))
            assertEquals(404, ping(null))
        }

        @Test
        fun keepsASessionWithoutATokenForCallersWithoutOne() {
            assertEquals(200, initialize(null))
            assertEquals(200, ping(null))
        }

        @Test
        fun givesASessionWithoutATokenToTheFirstCallerWithOne() {
            initialize(null)
            assertEquals(200, ping(claimsOf("alice")))
            assertEquals(404, ping(claimsOf("bob")))
            assertEquals(404, ping(null))
            assertEquals(200, ping(claimsOf("alice")))
        }

        @Test
        fun givesItToOnlyOneOfTwoCallersAtTheSameTime() {
            initialize(null)
            val alice = CompletableFuture.supplyAsync { ping(claimsOf("alice")) }
            val bob = CompletableFuture.supplyAsync { ping(claimsOf("bob")) }
            assertEquals(listOf(200, 404), listOf(alice.join(), bob.join()).sorted())
        }

        @Test
        fun keepsTheClaimAgainstACallerWithoutATokenAtTheSameTime() {
            initialize(null)
            val alice = CompletableFuture.supplyAsync { ping(claimsOf("alice")) }
            val nobody = CompletableFuture.supplyAsync { ping(null) }
            CompletableFuture.allOf(alice, nobody).join()
            assertEquals(404, ping(null))
            assertEquals(200, ping(claimsOf("alice")))
        }

        @Test
        fun doesNotGiveItToACallerThatTheGateRefuses() {
            initialize(null)
            assertEquals(403, ping(mapOf("sub" to "s", "client_id" to "s")))
            assertEquals(200, ping(null))
        }

        @Test
        fun neverReadsTheRulesInASessionThatTheCallerDoesNotOwn() {
            val used = ArrayList<String?>()
            val gate =
                mcp.endpoint(
                    ZitadelMcpEndpoint.Handler { request, _ ->
                        used.add(request.header("mcp-session-id"))
                        ZitadelHttpResponse.of(400)
                    },
                    options(),
                )
            gate.handle(
                mcp.request("tools/call", call("plain"), CLAIMS)
                    .withHeader("mcp-session-id", "of-another"),
            )
            assertFalse(used.contains("of-another"), used.toString())
        }

        @Test
        fun answers404ForASessionThatItDoesNotKnow() {
            val gate = mcp.endpoint(sessionful(todos()), options())
            val request =
                mcp.request("tools/call", call("plain"), CLAIMS)
                    .withHeader("mcp-session-id", "expired")
            assertEquals(404, gate.handle(request).status)
        }
    }

    class ARoleRuleNeedsAnActiveTeam {
        @Test
        fun refusesARoleRuleWhenTheCallerHasNoActiveTeam() {
            val mcp = McpFixture()
            val verifier = ZitadelTokenVerifier { token, _ ->
                ZitadelV5Dialect()
                    .principal(
                        ZitadelClaims(
                            mapOf("sub" to "u", "sid" to "s", "roles" to listOf("admin")),
                        ),
                        token,
                    )
            }
            val endpoint = mcp.endpoint(hard(), options().verifier(verifier))
            assertEquals(
                403,
                endpoint.handle(mcp.request("tools/call", call("admin"), CLAIMS)).status,
            )
        }
    }

    class AStatefulSessionWorksWithTheSDKClient {
        @Test
        fun answersACallThroughAStatefulSession() {
            val mcp = McpFixture()
            val endpoint = mcp.endpoint(sessionful(todos()), options())
            endpoint.handle(mcp.request("initialize", PARAMS, CLAIMS))
            val response =
                endpoint.handle(
                    mcp.request("tools/call", call("plain"), CLAIMS)
                        .withHeader("mcp-session-id", "s1"),
                )
            assertEquals(200, response.status)
            assertTrue(response.text().contains("user-1"), response.text())
        }
    }

    class AClientThatLogsInAfterConnectingKeepsItsSession {
        @Test
        fun letsAClientLogInWithoutANewSession() {
            val mcp = McpFixture()
            val endpoint = mcp.endpoint(sessionful(hard()), options())
            endpoint.handle(mcp.request("initialize", PARAMS, null))
            fun attempt(claims: Map<String, Any?>?): ZitadelHttpResponse =
                endpoint.handle(
                    mcp.request("tools/call", call("plain"), claims)
                        .withHeader("mcp-session-id", "s1"),
                )
            assertEquals(401, attempt(null).status)
            assertEquals(200, attempt(mapOf("sub" to "alice")).status)
            assertEquals(404, attempt(mapOf("sub" to "bob")).status)
        }
    }

    class ACallerWithoutATokenReadsAndEndsItsSession {
        @Test
        fun answersTheStreamsAsShared() {
            for (one in Json.list(Json.parse(MCP_GATE_STREAMS))) {
                val c = Json.map(one)
                val shared = Shared()
                val gate = shared.mcp.endpoint(sessionful(Server()), options())
                shared.send(
                    gate,
                    c["opener"] as? String,
                    "POST",
                    message("initialize", emptyMap<String, Any>()),
                    null,
                )
                val response =
                    shared.send(gate, c["caller"] as? String, c["method"].toString(), null, "s1")
                assertEquals(number(c["status"]), response.status, "$c")
            }
        }
    }

    class SharedNoAnonymousListingCases {
        @Test
        fun refusesAListWithoutAToken() {
            val shared = Shared()
            val closed = Json.map(Json.parse(MCP_GATE_NO_ANONYMOUS_LISTING))
            val config = options().anonymousListing(false)
            val response =
                shared.send(
                    shared.mcp.endpoint(Server(), config),
                    null,
                    "POST",
                    message(closed["method"].toString(), emptyMap<String, Any>()),
                    null,
                )
            assertEquals(number(closed["status"]), response.status)
        }
    }

    class SharedAnonymousCallCases {
        @Test
        fun refusesACallToAPrivateToolWithoutAToken() {
            val shared = Shared()
            val response =
                shared.send(
                    shared.mcp.endpoint(notes(), options()),
                    null,
                    "POST",
                    message(
                        "tools/call",
                        mapOf("name" to "secret", "arguments" to emptyMap<String, Any>()),
                    ),
                    null,
                )
            assertEquals(401, response.status)
        }
    }

    class ASessionKeepsTheRulesOfItsServer {
        @Test
        fun keepsTheRulesWhenALaterRequestAsksForAnotherServer() {
            val mcp = McpFixture()
            val strictServer = Server().tool("do", ZitadelPolicy.ofRoles("admin"))
            val openServer = Server().tool("do", ZitadelPolicy.builder().isPublic(true).meta())
            val chosen = ZitadelMcpEndpoint.Handler { request, principal ->
                val id = request.header("mcp-session-id")
                when {
                    id != null && id != "s1" -> ZitadelHttpResponse.of(404)
                    id == null && !request.text().contains("initialize") ->
                        ZitadelHttpResponse.of(400)
                    else -> {
                        val server =
                            if (id == null && request.header("x-open") != null) openServer
                            else strictServer
                        val response = server.handle(request, principal)
                        if (id == null && request.text().contains("initialize")) {
                            response.withHeader("mcp-session-id", "s1")
                        } else {
                            response
                        }
                    }
                }
            }
            val endpoint = mcp.endpoint(chosen, options())
            endpoint.handle(mcp.request("initialize", PARAMS, CLAIMS))
            fun attempt(session: String): Int =
                endpoint
                    .handle(
                        mcp.request("tools/call", call("do"), CLAIMS)
                            .withHeader("mcp-session-id", session)
                            .withHeader("x-open", "1"),
                    )
                    .status
            assertEquals(403, attempt("s1"))
            assertEquals(404, attempt("unknown"))
        }
    }

    class ASpanCarriesTheReasonOfARefusal {
        @Test
        fun publishesTheCodeOfARefusedCall() {
            val mcp = McpFixture()
            val codes = ArrayList<Any?>()
            val telemetry =
                object : ZitadelTelemetry {
                    override fun <T> observe(
                        span: String,
                        attributes: MutableMap<String, Any>,
                        work: (MutableMap<String, Any>) -> T,
                    ): T {
                        val result = work(attributes)
                        if (span == ZitadelAttributes.SPAN_MCP_CALL) {
                            codes.add(attributes[ZitadelAttributes.ERROR_CODE])
                        }
                        return result
                    }
                }
            val auth =
                ZitadelAuth(
                    ZitadelAuthConfig.builder().issuer(mcp.issuer.issuer()).clientId("app").build(),
                    ZitadelAuthOptions.builder()
                        .http(mcp.issuer)
                        .clock(mcp.clock)
                        .telemetry(telemetry)
                        .build(),
                )
            val endpoint = ZitadelMcpEndpoint(auth, todos(), options())
            val request = mcp.request("tools/call", call("strong"), CLAIMS)
            endpoint.handle(request)
            endpoint.handle(
                request.withHeader("authorization", "Bearer " + mcp.token(CLAIMS) + "x"),
            )
            endpoint.handle(mcp.request("tools/call", call("strong"), null))
            assertEquals<List<Any?>>(
                listOf("assurance_required", "token_invalid", "login_required"),
                codes,
            )
        }
    }

    class AnEntryOfANewKindIsFoundAfterTheFirstRead {
        private val mcp = McpFixture()

        @Test
        fun readsTheRulesAgainForAnEntryThatItDoesNotKnow() {
            val server = Server().tool("plain", null)
            val endpoint = mcp.endpoint(server, options())
            assertEquals(
                200,
                endpoint.handle(mcp.request("tools/call", call("plain"), CLAIMS)).status,
            )
            server.prompt("late", null)
            assertEquals(
                200,
                endpoint.handle(mcp.request("prompts/get", call("late"), CLAIMS)).status,
            )
        }

        @Test
        fun readsTheRulesForUnknownEntriesAtMostOnceASecond() {
            val server = Server()
            val endpoint = mcp.endpoint(server, options())
            val request = mcp.request("tools/call", call("gone"), CLAIMS)
            endpoint.handle(request)
            val first = server.seen.size
            endpoint.handle(request)
            endpoint.handle(request)
            assertEquals(first, server.seen.size)
            mcp.clock.advance(Duration.ofSeconds(1))
            endpoint.handle(request)
            assertTrue(server.seen.size > first)
        }
    }

    class SessionsWithoutATokenAreBounded {
        @Test
        fun closesTheLeastRecentlyUsedOneForOneMoreThan1000() {
            val mcp = McpFixture()
            val made = AtomicInteger()
            val closed = ArrayList<String?>()
            val endpoint =
                mcp.endpoint(
                    ZitadelMcpEndpoint.Handler { request, _ ->
                        if (request.method == "DELETE") {
                            closed.add(request.header("mcp-session-id"))
                            ZitadelHttpResponse.of(200)
                        } else {
                            val id = request.header("mcp-session-id")
                            ZitadelHttpResponse.of(200)
                                .withHeader("mcp-session-id", id ?: "s${made.incrementAndGet()}")
                        }
                    },
                    options(),
                )
            val initialize = mcp.request("initialize", emptyMap<String, Any>(), null)
            val use = { session: String ->
                endpoint
                    .handle(
                        mcp.request("ping", emptyMap<String, Any>(), null)
                            .withHeader("mcp-session-id", session),
                    )
                    .status
            }
            repeat(1000) {
                assertEquals(200, endpoint.handle(initialize).status)
            }
            mcp.clock.advance(Duration.ofSeconds(1))
            assertEquals(200, use("s1"))
            endpoint.handle(initialize)
            assertEquals<List<String?>>(listOf("s2"), closed)
            assertEquals<List<Any?>>(
                listOf(404, 200, 200),
                listOf(use("s2"), use("s1"), use("s1001")),
            )
        }
    }

    class ARulesCacheKeepsTheSessionsOfEachOwner {
        private val empty = ListFilter.Rules(emptyList(), emptyList(), emptyList())

        @Test
        fun dropsTheOldestSessionOfTheOwnerAtItsLimitAndKeepsTheOthers() {
            val cache = SessionRulesByOwner(3)
            cache.put("alice", "a1", empty)
            cache.put("bob", "b1", empty)
            cache.put("alice", "a2", empty)
            cache.put("alice", "a3", empty)
            assertNull(cache.get("a1"))
            assertNotNull(cache.get("a2"))
            assertNotNull(cache.get("b1"))
        }

        @Test
        fun dropsTheOldestSessionOfAnyOwnerWhenTheCacheIsFull() {
            val cache = SessionRulesByOwner(2)
            cache.put("alice", "a1", empty)
            cache.put("bob", "b1", empty)
            cache.put("carol", "c1", empty)
            assertNull(cache.get("a1"))
            assertNotNull(cache.get("b1"))
            assertNotNull(cache.get("c1"))
        }

        @Test
        fun forgetsEveryRuleWhenTheServerChanges() {
            val cache = SessionRulesByOwner(2)
            cache.put("alice", "a1", empty)
            cache.clear()
            assertNull(cache.get("a1"))
        }
    }

    class AnOpenStreamEndsWhenItsTokenExpires {
        private val mcp = McpFixture()
        private val endpoint =
            mcp.endpoint(
                sessionful(ZitadelMcpEndpoint.Handler { _, _ -> ZitadelHttpResponse.of(200) }),
                options(),
            )

        @Test
        fun endsTheStreamWhenTheTokenOfItsCallerExpires() {
            val claims = mapOf("sub" to "ada", "exp" to mcp.clock.now().epochSecond + 1)
            endpoint.handle(mcp.request("initialize", PARAMS, claims))
            val events =
                checkNotNull(
                    endpoint
                        .open(bare("GET", mcp, claims).withHeader("mcp-session-id", "s1"))
                        .events,
                )
            val closed = CountDownLatch(1)
            events.onEnd { closed.countDown() }
            assertTrue(closed.await(10, TimeUnit.SECONDS), "the stream stayed open past its token")
        }
    }

    class AClaimedSessionClosesItsAnonymousStream {
        private val mcp = McpFixture()
        private val endpoint =
            mcp.endpoint(
                sessionful(Server().tool("admin", ZitadelPolicy.ofRoles("admin"))),
                options(),
            )

        private fun listening(): ZitadelMcpEndpoint.Events {
            endpoint.handle(mcp.request("initialize", PARAMS, null))
            return checkNotNull(
                endpoint.open(bare("GET", mcp, null).withHeader("mcp-session-id", "s1")).events,
            )
        }

        private fun ping(claims: Map<String, Any?>?) {
            endpoint.handle(
                mcp.request("ping", emptyMap<String, Any>(), claims)
                    .withHeader("mcp-session-id", "s1"),
            )
        }

        @Test
        fun endsTheStreamWhenACallerWithATokenTakesTheSession() {
            val events = listening()
            val closed = AtomicBoolean()
            events.onEnd { closed.set(true) }
            ping(mapOf("sub" to "ada"))
            assertTrue(closed.get())
            assertTrue(events.ended())
            assertEquals(0, events.filter("data: later\n\n".toByteArray()).size)
        }

        @Test
        fun leavesThePlaceOfTheStreamFreeForTheOwner() {
            listening()
            ping(mapOf("sub" to "ada"))
            val owned =
                endpoint.open(
                    bare("GET", mcp, mapOf("sub" to "ada")).withHeader("mcp-session-id", "s1"),
                )
            assertEquals(200, owned.response.status)
        }

        @Test
        fun keepsTheStreamOpenForARequestWithoutAToken() {
            val events = listening()
            ping(null)
            assertFalse(events.ended())
        }

        @Test
        fun filtersTheEventsOfAStreamAlsoAcrossChunks() {
            val events = listening()
            val list =
                "{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"tools\":[{\"name\":\"admin\",\"_meta\":" +
                    Json.write(ZitadelPolicy.ofRoles("admin")) +
                    "}]}}"
            assertEquals(0, events.filter(("data: " + list).toByteArray()).size)
            val sent = events.filter("\r\n\r\n".toByteArray()).decodeToString()
            assertFalse(sent.contains("\"admin\""), sent)
            assertTrue(sent.endsWith("\n\n"), sent)
        }

        private fun nested(depth: Int): ZitadelHttpResponse {
            val server = ZitadelMcpEndpoint.Handler { request, _ ->
                val result =
                    if (request.text().contains("tools/list")) {
                        "{\"tools\":[{\"name\":\"secret\",\"_meta\":" +
                            Json.write(ZitadelPolicy.ofRoles("admin")) +
                            "}],\"deep\":" +
                            "[".repeat(depth) +
                            "1".repeat(200) +
                            "]".repeat(depth) +
                            "}"
                    } else {
                        "{}"
                    }
                ZitadelHttpResponse.json(
                    200,
                    "\ufeff{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":" + result + "}",
                )
            }
            return mcp.endpoint(server, options())
                .handle(mcp.request("tools/list", emptyMap<String, Any>(), null))
        }

        @Test
        fun filtersAnAnswerThatOnlyAServerMaySend() {
            val response = nested(200)
            assertFalse(response.text().contains("secret"), response.text())
            assertTrue(response.text().contains("\"tools\":[]"), response.text())
        }

        @Test
        fun refusesAnAnswerThatIsTooDeepToRead() {
            val response = nested(5000)
            assertFalse(response.text().contains("secret"), response.text())
            assertTrue(response.text().contains("-32603"), response.text())
        }
    }

    private class Proofs(
        allowBearer: Boolean?,
        nonce: ZitadelSealer?,
        config: ZitadelMcpEndpoint.Options,
        maxProofsPerUser: Int? = null,
    ) {
        val mcp = McpFixture()
        val sender = ZitadelDPoPSender(TestKeys.signer(), mcp.clock)
        val bound = mcp.token(mapOf("cnf" to mapOf("jkt" to sender.thumbprint())))
        val bearer = mcp.token(mapOf("sub" to "bob"))
        val endpoint: ZitadelMcpEndpoint

        init {
            val server =
                Server()
                    .tool(
                        "pay",
                        ZitadelPolicy.builder().proof(ZitadelProof.DPOP).scopes("pay").meta(),
                    )
                    .tool("proof", ZitadelPolicy.builder().proof(ZitadelProof.DPOP).meta())
                    .tool("plain", null)
                    .tool("open", ZitadelPolicy.builder().isPublic(true).meta())
            if (allowBearer != null) {
                config.proofs(
                    ZitadelDPoPChecker(
                        ZitadelReplayGuard(ZitadelMemoryCache(100, mcp.clock)),
                        null,
                        null,
                        nonce,
                        allowBearer,
                        mcp.clock,
                        maxProofsPerUser,
                    ),
                )
            }
            endpoint = mcp.endpoint(server, config)
        }

        constructor(allowBearer: Boolean?) : this(allowBearer, null, options())

        fun call(
            scheme: String,
            token: String,
            name: String,
            url: String,
            nonce: String?,
        ): ZitadelHttpResponse {
            var request =
                post(message("tools/call", mapOf("name" to name))).withUrl(URI.create(url))
            if (scheme == "Bearer") {
                request = request.withHeader("authorization", "Bearer $token")
            } else if (scheme == "DPoP") {
                val signed =
                    sender.prove(
                        ZitadelHttpRequest.of("POST", URL),
                        ZitadelAccessToken.of(token),
                        nonce,
                    )
                request =
                    request
                        .withHeader("authorization", "DPoP $token")
                        .withHeader("dpop", signed.header("dpop"))
            }
            return endpoint.handle(request)
        }

        fun call(scheme: String, token: String, name: String): ZitadelHttpResponse {
            val credential =
                when (token) {
                    "bound" -> bound
                    "bearer" -> bearer
                    else -> token
                }
            return call(scheme, credential, name, URL, null)
        }
    }

    class AToolThatNeedsDPoP {
        @Test
        fun answers() {
            val rows =
                table(
                    '|',
                    "DPoP|bound|proof|200|user-1|",
                    "DPoP|bound|plain|200|user-1|",
                    "Bearer|bearer|plain|200|bob|",
                    "''|''|open|200|nobody|",
                    "Bearer|bearer|proof|401|DPoP error=\"invalid_token\"|Bearer",
                    "''|''|proof|401|DPoP scope=\"pay\", resource_metadata=|Bearer",
                    "Bearer|bound|open|401|Bearer error=\"invalid_token\"|",
                    "DPoP|bound|pay|403|DPoP error=\"insufficient_scope\", scope=\"pay\"|Bearer",
                    "''|''|plain|401|Bearer scope=\"pay\", resource_metadata=|",
                )
            for (row in rows) {
                val response =
                    Proofs(true).call(row[0].orEmpty(), row[1].orEmpty(), row[2].orEmpty())
                val said = says(response)
                assertEquals(row[3].orEmpty().toInt(), response.status, said)
                assertTrue(said.contains(row[4].orEmpty()), said)
                row[5]?.let { assertFalse(said.contains(it), said) }
            }
        }

        @Test
        fun answers429ToAUserWithTooManyUnexpiredProofs() {
            val app = Proofs(true, null, options(), 1)
            app.call("DPoP", "bound", "plain")
            val answer = app.call("DPoP", "bound", "plain")
            assertEquals(429, answer.status, says(answer))
            assertEquals("5", answer.header("retry-after"))
            assertNull(answer.header("www-authenticate"))
        }

        @Test
        fun checksTheProofAgainstTheAddressOfTheServerWhereverItIsMounted() {
            val app = Proofs(true)
            val response =
                app.call("DPoP", app.bound, "proof", "https://mcp.example.com/other", null)
            assertEquals(200, response.status, says(response))
        }

        @Test
        fun letsABrowserReadTheNonce() {
            val app = Proofs(true, nonce(), options())
            val response = app.call("DPoP", "bound", "proof")
            assertEquals(401, response.status)
            assertTrue(says(response).contains("DPoP error=\"use_dpop_nonce\""), says(response))
            assertNotNull(response.header("dpop-nonce"))
            val other = app.endpoint.handle(bare("DELETE", app.mcp, null).withHeader("origin", OWN))
            assertTrue(
                assertNotNull(other.header("access-control-expose-headers")).contains("DPoP-Nonce"),
            )
        }

        @Test
        fun sendsANewNonceWithAServedCallAndWithARefusal() {
            val app = Proofs(true, nonce(), options())
            val sealedNonce = app.call("DPoP", "bound", "proof").header("dpop-nonce")
            app.mcp.clock.advance(Duration.ofSeconds(200))
            val served = app.call("DPoP", app.bound, "proof", URL, sealedNonce)
            assertEquals(200, served.status, says(served))
            assertNotNull(served.header("dpop-nonce"))
            val refused = app.call("DPoP", app.bound, "pay", URL, sealedNonce)
            assertEquals(403, refused.status, says(refused))
            assertNotNull(refused.header("dpop-nonce"))
        }

        @Test
        fun takesAnEmptyAuthorizationHeaderAsNone() {
            val app = Proofs(true)
            val request =
                post(message("tools/call", mapOf("name" to "open"))).withHeader("authorization", "")
            assertEquals(200, app.endpoint.handle(request).status)
        }

        @Test
        fun leavesASignedBodyToACheckerOfSignatures() {
            val mcp = McpFixture()
            val signer = TestKeys.signer()
            val endpoint =
                mcp.endpoint(
                    todos(),
                    options()
                        .proofs(ZitadelHttpSignatureChecker(listOf(signer.publicKey), mcp.clock)),
                )
            val request = post(message("tools/list", emptyMap<String, Any>()))
            val signed =
                ZitadelHttpSignatureSender(signer, null, mcp.clock)
                    .prove(request, ZitadelAccessToken.of(mcp.token(CLAIMS)), null)
            assertEquals(200, endpoint.handle(signed).status)
        }
    }

    class AGateWithoutBearerTokens {
        private fun app(): Proofs = Proofs(false, null, options().anonymousListing(false))

        @Test
        fun refusesToBuildWithAnonymousListing() {
            assertEquals("anonymousListing", field { Proofs(false) })
        }

        @Test
        fun answers() {
            val rows =
                table(
                    '|',
                    "DPoP|bound|plain|200|user-1",
                    "DPoP|bound|open|500|''",
                    "Bearer|bearer|plain|401|DPoP error=\"invalid_token\"",
                    "''|''|open|401|DPoP scope=\"pay\", resource_metadata=",
                )
            for (row in rows) {
                val response = app().call(row[0].orEmpty(), row[1].orEmpty(), row[2].orEmpty())
                val said = says(response)
                assertEquals(row[3].orEmpty().toInt(), response.status, said)
                assertTrue(said.contains(row[4].orEmpty()), said)
                assertFalse(said.contains("Bearer "), said)
            }
        }

        @Test
        fun saysInItsDocumentThatTokensMustBeBound() {
            val document = Json.`object`(app().endpoint.metadata().text())
            assertEquals(true, document["dpop_bound_access_tokens_required"])
        }
    }

    class ADPoPRuleNeedsAChecker {
        @Test
        fun answers500ForARuleThatNoCheckerCanServe() {
            val app = Proofs(null)
            assertEquals(500, app.call("Bearer", "bearer", "proof").status)
        }
    }
}
