package com.zitadel.auth.policy

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.auth.ZitadelAuthOptions
import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.dialect.ZitadelV4Dialect
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.internal.Json
import com.zitadel.auth.permission.ZitadelAnswer
import com.zitadel.auth.permission.ZitadelDecider
import com.zitadel.auth.permission.ZitadelQuestion
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.testkit.ZitadelFakeIssuer
import com.zitadel.auth.testkit.ZitadelFakeUser
import com.zitadel.auth.testkit.ZitadelFixedClock

/** Says no to every question about one value of one kind, and yes to the rest. */
internal class Denying(private val kind: String, private val value: String) : ZitadelDecider {
    override fun answers(): Set<String> = setOf(kind)

    override fun decide(questions: List<ZitadelQuestion>): List<ZitadelAnswer> = questions.map {
        if (it.subject.value == value) ZitadelAnswer.deny("no") else ZitadelAnswer.allow()
    }
}

/** Fails every question of one kind with the given error. */
internal class Failing(private val kind: String, private val error: RuntimeException) :
    ZitadelDecider {
    override fun answers(): Set<String> = setOf(kind)

    override fun decide(questions: List<ZitadelQuestion>): List<ZitadelAnswer> = throw error
}

/** An MCP server without an SDK, an issuer and requests against an endpoint. */
internal class McpFixture(decider: ZitadelDecider? = null) {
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
            ZitadelAuthOptions.builder()
                .http(issuer)
                .clock(clock)
                .decider(decider)
                .dialect(ZitadelV4Dialect())
                .build(),
        )

    /** The server: entries with their `_meta`; a null value has none. */
    internal class Server : ZitadelMcpEndpoint.Handler {
        val tools = LinkedHashMap<String, Map<String, Any?>?>()
        val prompts = LinkedHashMap<String, Map<String, Any?>?>()
        val resources = LinkedHashMap<String, Map<String, Any?>?>()
        val templates = LinkedHashMap<String, Map<String, Any?>?>()
        val schemas = LinkedHashMap<String, Any?>()
        val seen = ArrayList<ZitadelHttpRequest>()
        val principals = ArrayList<ZitadelPrincipal?>()

        fun tool(name: String, meta: Map<String, Any?>?): Server {
            tools[name] = meta
            return this
        }

        fun prompt(name: String, meta: Map<String, Any?>?): Server {
            prompts[name] = meta
            return this
        }

        fun resource(uri: String, meta: Map<String, Any?>?): Server {
            resources[uri] = meta
            return this
        }

        fun template(uri: String, meta: Map<String, Any?>?): Server {
            templates[uri] = meta
            return this
        }

        private fun list(key: String, entries: Map<String, Map<String, Any?>?>): List<Any?> {
            val out = ArrayList<Any?>()
            entries.forEach { (name, meta) ->
                out.add(
                    Json.of(
                        key,
                        name,
                        "inputSchema",
                        schemas.getOrElse(name) {
                            mapOf(
                                "type" to "object",
                                "properties" to mapOf("team_id" to mapOf("type" to "string")),
                            )
                        },
                        "_meta",
                        meta,
                    ),
                )
            }
            return out
        }

        override fun handle(
            request: ZitadelHttpRequest,
            principal: ZitadelPrincipal?,
        ): ZitadelHttpResponse {
            seen.add(request)
            principals.add(principal)
            if (request.method != "POST") {
                return ZitadelHttpResponse.of(if (request.method == "DELETE") 204 else 200)
            }
            val message = Json.map(Json.parse(request.text()))
            val method = message["method"].toString()
            val result: Any =
                when (method) {
                    "tools/list" -> mapOf("tools" to list("name", tools))
                    "prompts/list" -> mapOf("prompts" to list("name", prompts))
                    "resources/list" -> mapOf("resources" to list("uri", resources))
                    "resources/templates/list" ->
                        mapOf("resourceTemplates" to list("uriTemplate", templates))
                    else -> mapOf("by" to (principal?.id?.value ?: "nobody"))
                }
            return ZitadelHttpResponse.json(
                200,
                Json.write(Json.of("jsonrpc", "2.0", "id", message["id"], "result", result)),
            )
        }
    }

    fun endpoint(
        server: ZitadelMcpEndpoint.Handler,
        options: ZitadelMcpEndpoint.Options,
    ): ZitadelMcpEndpoint = ZitadelMcpEndpoint(auth, server, options)

    /** The request of ADA, who holds the role admin and the scope todos:delete in team t. */
    fun asAda(method: String, params: Any?): ZitadelHttpRequest =
        post(message(method, params))
            .withHeader("authorization", "Bearer " + issuer.token(ADA, URL))

    fun token(claims: Map<String, Any?>): String {
        val all = LinkedHashMap<String, Any?>(mapOf("aud" to URL))
        all.putAll(claims)
        all.putIfAbsent("auth_time", clock.now().epochSecond)
        all.putIfAbsent("amr", listOf("pwd"))
        return issuer.sign(all)
    }

    /** The request for [method] with [params]. [claims] is null for a caller without a token. */
    fun request(method: String, params: Any?, claims: Map<String, Any?>?): ZitadelHttpRequest {
        val request = post(message(method, params))
        return if (claims == null) request
        else request.withHeader("authorization", "Bearer " + token(claims))
    }

    companion object {
        const val URL = "https://mcp.example.com/mcp"
        val ADA = ZitadelFakeUser("ada", "t", listOf("admin"), listOf("todos:delete"), false)
        val ADMIN: Map<String, Any?> =
            mapOf("urn:zitadel:iam:org:project:roles" to mapOf("admin" to mapOf("t" to "x")))
        val TEAM: Map<String, Any?> = mapOf("urn:zitadel:iam:user:resourceowner:id" to "t")

        fun options(): ZitadelMcpEndpoint.Options =
            ZitadelMcpEndpoint.options(ZitadelResourceUrl.of(URL))

        fun post(body: String): ZitadelHttpRequest =
            ZitadelHttpRequest.of("POST", URL)
                .withHeader("host", "mcp.example.com")
                .withHeader("content-type", "application/json")
                .withHeader("accept", "application/json, text/event-stream")
                .withBody(body)

        fun message(method: String, params: Any?): String =
            Json.write(Json.of("jsonrpc", "2.0", "id", 1, "method", method, "params", params))

        /** The sorted names of the only list in the answer. */
        fun names(response: ZitadelHttpResponse, key: String): List<String> {
            val result = Json.map(Json.map(Json.parse(response.text()))["result"])
            val list = result.values.first { it is List<*> }
            return Json.list(list).map { Json.map(it)[key] as String }.sorted()
        }
    }
}
