package com.zitadel.auth.policy

import com.zitadel.auth.authzen.ZitadelCelSubset
import com.zitadel.auth.authzen.ZitadelEvaluation
import com.zitadel.auth.authzen.ZitadelExpressionEvaluator
import com.zitadel.auth.dialect.ZitadelPrincipalKind
import com.zitadel.auth.internal.Json
import com.zitadel.auth.policy.McpFixture.Companion.mapping
import com.zitadel.auth.policy.McpFixture.Companion.names
import com.zitadel.auth.policy.McpFixture.Companion.options
import com.zitadel.auth.policy.McpFixture.Decisions
import com.zitadel.auth.policy.McpFixture.Server
import com.zitadel.auth.port.ZitadelHttpResponse
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull
import kotlin.test.assertTrue

private const val COAZ_TOKEN = "{\"sub\":\"ada\",\"aud\":[\"x\"]}"

private const val COAZ_PARAMS =
    "{\"name\":\"refund\",\"arguments\":{\"invoiceId\":\"7\",\"amount\":2}}"

private const val COAZ_EXPRESSIONS =
    "[{\"expression\":\"token.sub\",\"value\":\"ada\"},{\"expression\":\"params.arguments.invoiceId\",\"v" +
        "alue\":\"7\"},{\"expression\":\"params.arguments.amount\",\"value\":2},{\"expression\":\"params.name" +
        "\",\"value\":\"refund\"},{\"expression\":\"'text'\",\"value\":\"text\"},{\"expression\":\"12\",\"val" +
        "ue\":12},{\"expression\":\"true\",\"value\":true},{\"expression\":\"token.?client_id\",\"absent\":tr" +
        "ue}]"

private const val COAZ_REFUSED =
    "[\"token.client_id\",\"size(token.sub)\",\"token.sub + 'a'\",\"other.x\",\"token\",\"params.argument" +
        "s.invoiceId.more\"]"

private const val COAZ_MAPPING =
    "{\"net.openid.authzen/coaz-mcp\":{\"evaluation\":{\"subject\":{\"type\":\"identity\",\"id\":\"\$token" +
        ".sub\"},\"action\":{\"name\":\"can_refund\"},\"resource\":{\"type\":\"invoice\",\"id\":\"\$params.arg" +
        "uments.invoiceId\"},\"context\":{\"agent\":\"\$token.?nothing\",\"amount\":\"\$params.arguments.amount" +
        "\",\"literal\":\"\$\$5\"}}}}"

private const val COAZ_EVALUATION =
    "{\"subject\":{\"type\":\"identity\",\"id\":\"ada\"},\"action\":{\"name\":\"can_refund\"},\"resource" +
        "\":{\"type\":\"invoice\",\"id\":\"7\"},\"context\":{\"amount\":2,\"literal\":\"\$5\"}}"

private val CLAIMS: Map<String, Any?> = emptyMap()

private fun refund(): Map<String, Any> {
    val context: Map<String, Any?> =
        mapOf("by" to mapOf("agent" to "\$token.?missing", "sub" to "\$token.sub"))
    val resource = ZitadelCoazResource("invoice", "\$params.arguments.team_id")
    return ZitadelPolicy.builder()
        .coaz(
            ZitadelCoazEvaluation("refund", resource, context),
            ZitadelCoazEvaluation("audit", resource, context),
        )
        .meta()
}

private fun todos(): Server =
    Server()
        .tool("plain", null)
        .tool("refund", refund())
        .tool("policy", mapOf(ZitadelPolicy.COAZ_KEY to emptyMap<String, Any?>()))

private fun code(body: String): Int {
    val error = Json.map(Json.`object`(body)["error"])
    return checkNotNull(error["code"] as? Number).toInt()
}

private fun listen(count: Int): Map<String, Any?> =
    mapOf("notifications" to mapOf("resourceSubscriptions" to (0 until count).map { "todo://$it" }))

private fun askDefault(method: String, params: Map<String, Any?>, type: String, id: String) {
    val mcp = McpFixture()
    val policy = Decisions.all(true)
    mcp.endpoint(todos(), options().decider(policy)).handle(mcp.request(method, params, CLAIMS))
    val question = policy.asked[0]
    assertEquals(method, question.action)
    assertEquals(type, question.resource.type)
    assertEquals(id, question.resource.id)
}

private fun askFor(id: String): Decisions {
    val mcp = McpFixture()
    val policy = Decisions.all(true)
    val endpoint = mcp.endpoint(todos(), options().decider(policy))
    val arguments = Json.`object`("{\"team_id\":$id}")
    endpoint.handle(
        mcp.request("tools/call", mapOf("name" to "refund", "arguments" to arguments), CLAIMS),
    )
    return policy
}

private fun read(expression: String): ZitadelExpressionEvaluator.Found =
    ZitadelCelSubset()
        .evaluate("\$$expression", Json.`object`(COAZ_TOKEN), Json.`object`(COAZ_PARAMS))

internal class CoazTest {
    companion object {
        internal fun hard(): Server {
            val mapped = mapping("refund", "invoice", "1")
            val pubmapped =
                LinkedHashMap<String, Any?>(ZitadelPolicy.builder().isPublic(true).meta())
            pubmapped.putAll(mapped)
            val admin = ZitadelPolicy.ofRoles("admin")
            val open = ZitadelPolicy.builder().isPublic(true).meta()
            return Server()
                .tool("plain", null)
                .tool("pub", open)
                .tool("mapped", mapped)
                .tool("pubmapped", pubmapped)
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
                .template(
                    "todo://{id}",
                    mapOf(
                        ZitadelPolicy.COAZ_KEY to
                            mapOf(
                                "evaluation" to
                                    mapOf(
                                        "action" to mapOf("name" to "watch"),
                                        "resource" to
                                            mapOf("type" to "todo", "id" to "\$params.uri"),
                                    ),
                            ),
                    ),
                )
                .resource("note://hidden", open)
                .prompt("ask", admin)
        }
    }

    private val mcp = McpFixture()
    private val policy = Decisions.all(true)
    private val endpoint = mcp.endpoint(todos(), options().decider(policy))
    private val hardEndpoint = mcp.endpoint(hard(), options().decider(policy))
    private val denying = Decisions.all(false)

    private fun gate(settings: ZitadelMcpEndpoint.Options): ZitadelMcpEndpoint =
        mcp.endpoint(hard(), settings.decider(denying))

    @Test
    fun asksTheDeclaredMappingOfAToolFilledFromTheCall() {
        val response =
            endpoint.handle(
                mcp.request(
                    "tools/call",
                    mapOf("name" to "refund", "arguments" to mapOf("team_id" to "i1")),
                    CLAIMS,
                ),
            )
        assertEquals(200, response.status)
        assertEquals(
            listOf("refund i1", "audit i1"),
            policy.asked.map { "${it.action} ${it.resource.id}" },
        )
        assertEquals(
            mapOf("by" to mapOf("sub" to policy.asked[0].subject.id)),
            policy.asked[0].context,
        )
    }

    @Test
    fun asksTheDefaultQuestionOf() {
        askDefault("tools/call", mapOf("name" to "plain"), "tool", "plain")
        askDefault("tools/list", emptyMap(), "mcp_server", McpFixture.URL)
    }

    @Test
    fun refusesAPromptThatDoesNotExistBeforeItAsks() {
        endpoint.handle(mcp.request("prompts/get", mapOf("name" to "\$token.sub"), CLAIMS))
        assertEquals(emptyList<ZitadelEvaluation>(), policy.asked)
    }

    @Test
    fun answers() {
        for ((down, expected) in listOf(false to -32001, true to -32603)) {
            val gate =
                mcp.endpoint(
                    todos(),
                    options().decider { questions ->
                        if (down) {
                            throw IllegalStateException("down")
                        }
                        Decisions.all(false).evaluate(questions)
                    },
                )
            val response = gate.handle(mcp.request("tools/call", mapOf("name" to "plain"), CLAIMS))
            assertEquals(expected, code(response.text()))
            assertTrue(response.text().contains("permission_missing"), response.text())
        }
    }

    @Test
    fun answersAMappingThatCannotBeFilledWithInvalidParams() {
        val response =
            endpoint.handle(
                mcp.request(
                    "tools/call",
                    mapOf("name" to "refund", "arguments" to emptyMap<String, Any?>()),
                    CLAIMS,
                ),
            )
        assertEquals(-32602, code(response.text()))
        assertEquals(emptyList<ZitadelEvaluation>(), policy.asked)
    }

    @Test
    fun refusesAMethodThatTheBindingDoesNotNameAndSkipsPings() {
        val unknown = endpoint.handle(mcp.request("other/thing", emptyMap<String, Any?>(), CLAIMS))
        assertEquals(-32001, code(unknown.text()))
        endpoint.handle(mcp.request("ping", emptyMap<String, Any?>(), CLAIMS))
        endpoint.handle(mcp.request("tools/list", emptyMap<String, Any?>(), null))
        assertEquals(emptyList<ZitadelEvaluation>(), policy.asked)
    }

    @Test
    fun refusesAMalformedMapping() {
        val response = endpoint.handle(mcp.request("tools/call", mapOf("name" to "policy"), CLAIMS))
        assertEquals(500, response.status)
    }

    @Test
    fun asksAboutTheUriThatTheServerServes() {
        hardEndpoint.handle(
            mcp.request("resources/read", mapOf("uri" to "https://files.example/a b"), CLAIMS),
        )
        assertEquals(listOf("https://files.example/a%20b"), policy.asked.map { it.resource.id })
    }

    @Test
    fun asksAboutBothFormsOfASubscribedUri() {
        hardEndpoint.handle(
            mcp.request("resources/subscribe", mapOf("uri" to "https://files.example/a b"), CLAIMS),
        )
        assertEquals(
            listOf("https://files.example/a b", "https://files.example/a%20b"),
            policy.asked.map { it.resource.id },
        )
    }

    @Test
    fun declaresAMappingWithTheCallerAsTheSubject() {
        val written = Json.map(mapping("read", "doc", "1")[ZitadelPolicy.COAZ_KEY])
        val subject = Json.map(Json.map(written["evaluation"])["subject"])
        assertEquals("\$token.sub", subject["id"])
    }

    @Test
    fun needsATokenForAMappedToolWhenADecisionPointDecides() {
        val call = mcp.request("tools/call", mapOf("name" to "pubmapped"), null)
        assertEquals(401, gate(options()).handle(call).status)
    }

    @Test
    fun answersWithoutATokenNextToADecisionPoint() {
        val rows =
            listOf(
                Triple("tools/list", "name", "plain pub"),
                Triple("prompts/list", "name", ""),
                Triple("resources/list", "uri", ""),
                Triple(
                    "resources/templates/list",
                    "uriTemplate",
                    "https://files.example/{+path} note://{+rest}",
                ),
            )
        for ((method, key, expected) in rows) {
            val response =
                gate(options()).handle(mcp.request(method, emptyMap<String, Any?>(), null))
            val want = if (expected.isEmpty()) emptyList<String>() else expected.split(" ")
            assertEquals(want, names(response, key))
            assertEquals(emptyList<ZitadelEvaluation>(), denying.asked)
        }
    }

    @Test
    fun listsToACallerWithoutATokenAlsoWhatIsVisibleToEveryone() {
        val response =
            gate(options().visibleToEveryone(true))
                .handle(mcp.request("tools/list", emptyMap<String, Any?>(), null))
        assertEquals(
            listOf(
                "admin",
                "machine",
                "mapped",
                "owner_team",
                "plain",
                "pub",
                "pubmapped",
                "scoped",
            ),
            names(response, "name"),
        )
    }

    @Test
    fun needsATokenForAListWhenAnonymousListingIsOffNextToADecisionPoint() {
        val list = mcp.request("tools/list", emptyMap<String, Any?>(), null)
        assertEquals(401, gate(options().anonymousListing(false)).handle(list).status)
    }

    @Test
    fun letsAPublicToolWithoutAMappingStayOpenNextToADecisionPoint() {
        val response =
            gate(options()).handle(mcp.request("tools/call", mapOf("name" to "pub"), null))
        assertTrue(response.text().contains("nobody"), response.text())
    }

    @Test
    fun takes19SubscriptionsWithTheNotificationsAndTheMappingInTheQuestions() {
        hardEndpoint.handle(mcp.request("subscriptions/listen", listen(19), CLAIMS))
        assertEquals("subscriptions/listen", policy.asked[0].action)
        assertEquals(
            listen(19)["notifications"],
            checkNotNull(policy.asked[0].context)["notifications"],
        )
        assertEquals(20, policy.asked.size)
        for (one in policy.asked.subList(1, 20)) {
            assertEquals("watch", one.action)
            assertNull(checkNotNull(one.context)["notifications"])
        }
    }

    @Test
    fun refuses20SubscriptionsOfOneCallAndAsksNothing() {
        val response = hardEndpoint.handle(mcp.request("subscriptions/listen", listen(20), CLAIMS))
        assertEquals(400, response.status)
        assertEquals(emptyList<ZitadelEvaluation>(), policy.asked)
    }

    @Test
    fun authorizesTheWholeNumber() {
        for (id in listOf("42", "-7", "9007199254740991")) {
            val policy = askFor(id)
            assertEquals(id, policy.asked[0].resource.id)
        }
    }

    @Test
    fun refusesTheNumber() {
        for (id in listOf("1.5", "1e-7", "9007199254740992", "1e21", "1e30")) {
            val policy = askFor(id)
            assertEquals(emptyList<ZitadelEvaluation>(), policy.asked)
        }
    }

    @Test
    fun readTheSharedExpressions() {
        for (one in Json.list(Json.parse(COAZ_EXPRESSIONS))) {
            val c = Json.map(one)
            val found = read(checkNotNull(Json.text(c["expression"])))
            val absent = c["absent"] == true
            assertEquals(!absent, found.present, c.toString())
            if (!absent) {
                assertEquals(
                    Json.parse(Json.write(c["value"])),
                    Json.parse(Json.write(found.value)),
                    c.toString(),
                )
            }
        }
    }

    @Test
    fun refuseTheSharedExpressions() {
        for (one in Json.list(Json.parse(COAZ_REFUSED))) {
            val expression = checkNotNull(one as? String)
            assertFailsWith<RuntimeException>(expression) { read(expression) }
        }
    }

    @Test
    fun asksTheDecisionPointAsTheSharedMappingSays() {
        val server = Server().tool("refund", Json.`object`(COAZ_MAPPING))
        val response: ZitadelHttpResponse =
            mcp.endpoint(server, options().decider(policy))
                .handle(
                    mcp.request(
                        "tools/call",
                        mapOf(
                            "name" to "refund",
                            "arguments" to mapOf("invoiceId" to "7", "amount" to 2),
                        ),
                        mapOf("sub" to "ada"),
                    ),
                )
        assertEquals(200, response.status)
        val want = Json.`object`(COAZ_EVALUATION)
        val found = ArrayList<String>()
        for (one in policy.asked) {
            found.add(one.action)
            assertEquals(Json.map(want["subject"])["id"], one.subject.id)
            assertEquals(Json.map(want["resource"])["id"], one.resource.id)
            assertEquals(
                Json.parse(Json.write(want["context"])),
                Json.parse(Json.write(one.context)),
            )
        }
        assertEquals(listOf(Json.map(want["action"])["name"]), found)
    }
}
