package com.zitadel.auth.policy

import com.zitadel.auth.dialect.ZitadelPrincipalKind
import com.zitadel.auth.internal.Json
import com.zitadel.auth.permission.ZitadelAnswer
import com.zitadel.auth.policy.McpFixture.Companion.ADMIN
import com.zitadel.auth.policy.McpFixture.Companion.TEAM
import com.zitadel.auth.policy.McpFixture.Companion.URL
import com.zitadel.auth.policy.McpFixture.Companion.mapping
import com.zitadel.auth.policy.McpFixture.Companion.message
import com.zitadel.auth.policy.McpFixture.Companion.names
import com.zitadel.auth.policy.McpFixture.Companion.options
import com.zitadel.auth.policy.McpFixture.Companion.post
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.testkit.ZitadelFakeUser
import java.util.concurrent.CompletableFuture
import java.util.concurrent.atomic.AtomicInteger
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

internal class FilterTest {
    private class Shared {
        val callers: Map<String, Any?> = Json.map(Json.parse(CALLERS))
        val mcp = McpFixture()

        companion object {
            fun meta(value: Any?): Map<String, Any?>? =
                if (value == null) null else mapOf(ZitadelPolicy.ACCESS_KEY to value)
        }

        fun entries(entries: Map<String, Any?>): McpFixture.Server {
            val server = McpFixture.Server()
            entries.forEach { (name, value) ->
                val entry = Json.map(value)
                val meta = LinkedHashMap<String, Any?>()
                val rule =
                    if (entry.containsKey("rule") || entry.containsKey("mapped")) entry["rule"]
                    else value
                if (rule != null && !(rule is Map<*, *> && rule.isEmpty())) {
                    meta[ZitadelPolicy.ACCESS_KEY] = rule
                }
                if (entry["mapped"] == true) {
                    meta.putAll(MAPPING)
                }
                server.tool(name, meta)
            }
            return server
        }

        fun send(
            endpoint: ZitadelMcpEndpoint,
            caller: Any?,
            method: String,
            params: Any?,
        ): ZitadelHttpResponse {
            var request = post(message(method, params))
            if (caller != null) {
                val name = caller as? String ?: error("caller is not text")
                val fields = Json.map(callers[name])
                val user =
                    ZitadelFakeUser(
                        name,
                        fields["team"] as? String ?: error("team is not text"),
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

    @Test
    fun listAsShared() {
        val shared = Shared()
        val entries = Json.map(Json.parse(VISIBILITY_ENTRIES))
        for (one in Json.list(Json.parse(VISIBILITY_LISTS))) {
            val c = Json.map(one)
            val endpoint =
                shared.mcp.endpoint(
                    shared.entries(entries),
                    options().visibleToEveryone(c["visibleToEveryone"] == true),
                )
            val response =
                shared.send(endpoint, c["caller"], "tools/list", emptyMap<String, Any?>())
            assertEquals(sorted(c["names"]), names(response, "name"), c.toString())
        }
    }

    @Test
    fun answerCallsAsShared() {
        val shared = Shared()
        val entries = Json.map(Json.parse(VISIBILITY_ENTRIES))
        val endpoint =
            shared.mcp.endpoint(shared.entries(entries), options().visibleToEveryone(true))
        for (one in Json.list(Json.parse(VISIBILITY_CALLS))) {
            val c = Json.map(one)
            val response =
                shared.send(endpoint, c["caller"], "tools/call", mapOf("name" to c["tool"]))
            assertEquals(asNumber(c["status"]), response.status, c.toString())
        }
    }

    @Test
    fun answersTheBrokenRuleWith500() {
        val shared = Shared()
        for (one in Json.list(Json.parse(VISIBILITY_MALFORMED))) {
            val server = McpFixture.Server().tool("broken", Shared.meta(one))
            val endpoint = shared.mcp.endpoint(server, options())
            val response = shared.send(endpoint, "ada", "tools/call", mapOf("name" to "broken"))
            assertEquals(500, response.status, Json.write(one))
        }
    }

    @Test
    fun leavesAnEntryWithABrokenRuleOutOfItsList() {
        val mcp = McpFixture()
        val server = coazHard().tool("broken", mapOf(ZitadelPolicy.ACCESS_KEY to null))
        val response =
            sendFrom(
                mcp,
                mcp.endpoint(server, options()),
                "tools/list",
                emptyMap<String, Any?>(),
                CLAIMS,
            )
        assertEquals(listOf("plain", "pub", "scoped"), names(response, "name"))
    }

    @Test
    fun listsEveryToolByTheGate() {
        for (loggedIn in listOf(false, true)) {
            val mcp = McpFixture()
            val endpoint = mcp.endpoint(coazHard(), options().visibleToEveryone(true))
            val claims = if (loggedIn) CLAIMS else null
            assertEquals(
                listOf("admin", "machine", "owner_team", "plain", "pub", "scoped"),
                names(
                    sendFrom(mcp, endpoint, "tools/list", emptyMap<String, Any?>(), claims),
                    "name",
                ),
                loggedIn.toString(),
            )
            assertEquals(
                if (loggedIn) 403 else 401,
                sendFrom(mcp, endpoint, "tools/call", mapOf("name" to "admin"), claims).status,
                loggedIn.toString(),
            )
        }
    }

    @Test
    fun listsNothingWithoutATokenWhenAnonymousListingIsOff() {
        val mcp = McpFixture()
        val endpoint =
            mcp.endpoint(coazHard(), options().anonymousListing(false).visibleToEveryone(true))
        assertEquals(
            401,
            sendFrom(mcp, endpoint, "tools/list", emptyMap<String, Any?>(), null).status,
        )
    }

    @Test
    fun letsOneEntryBeVisibleToEveryone() {
        val rows =
            listOf(
                Triple("tools/list", "name", "shown"),
                Triple("prompts/list", "name", "shown"),
                Triple("resources/list", "uri", "note://shown"),
                Triple("resources/templates/list", "uriTemplate", "shown://{id}"),
            )
        for ((method, key, shown) in rows) {
            val mcp = McpFixture()
            val endpoint = mcp.endpoint(visible(), options())
            assertEquals(
                listOf(shown),
                names(sendFrom(mcp, endpoint, method, emptyMap<String, Any?>(), null), key),
                method,
            )
            assertEquals(
                listOf(shown),
                names(sendFrom(mcp, endpoint, method, emptyMap<String, Any?>(), CLAIMS), key),
                method,
            )
        }
    }

    @Test
    fun letsOneEntryStayHiddenFromTheRest() {
        val rows =
            listOf(
                Triple("tools/list", "name", "hidden"),
                Triple("prompts/list", "name", "hidden"),
                Triple("resources/list", "uri", "note://hidden"),
                Triple("resources/templates/list", "uriTemplate", "hidden://{id}"),
            )
        for ((method, key, hidden) in rows) {
            val mcp = McpFixture()
            val endpoint = mcp.endpoint(visible(), options().visibleToEveryone(true))
            val listed = names(sendFrom(mcp, endpoint, method, emptyMap<String, Any?>(), null), key)
            assertEquals(2, listed.size, listed.toString())
            assertFalse(listed.contains(hidden), listed.toString())
        }
    }

    @Test
    fun listsAResource() {
        data class Case(
            val gate: Boolean,
            val own: Boolean?,
            val template: Boolean?,
            val expected: String,
        )

        val cases =
            listOf(
                Case(false, true, true, "note://one"),
                Case(false, true, false, ""),
                Case(false, true, null, ""),
                Case(false, null, true, ""),
                Case(false, null, null, ""),
                Case(true, null, false, ""),
                Case(true, false, null, ""),
                Case(true, null, null, "note://one"),
            )
        for (c in cases) {
            val mcp = McpFixture()
            val server =
                McpFixture.Server()
                    .resource("note://one", overlap(c.own))
                    .template("note://{id}", overlap(c.template))
            val endpoint = mcp.endpoint(server, options().visibleToEveryone(c.gate))
            val response =
                sendFrom(mcp, endpoint, "resources/list", emptyMap<String, Any?>(), CLAIMS)
            assertEquals(split(c.expected), names(response, "uri"), c.toString())
        }
    }

    @Test
    fun hidesAnEntryWithAMappingThatNoDecisionPointCanCheck() {
        val mcp = McpFixture()
        val endpoint = mcp.endpoint(coazHard(), options().visibleToEveryone(true))
        val response = sendFrom(mcp, endpoint, "tools/list", emptyMap<String, Any?>(), null)
        val listed = names(response, "name")
        assertFalse(listed.contains("mapped") || listed.contains("pubmapped"), listed.toString())
    }

    @Test
    fun neverLetsAnEntryRunBecauseItIsVisible() {
        val rows =
            listOf(
                Triple("tools/call", "name", "shown"),
                Triple("prompts/get", "name", "shown"),
                Triple("resources/read", "uri", "note://shown"),
            )
        for ((method, key, value) in rows) {
            val mcp = McpFixture()
            val endpoint = mcp.endpoint(visible(), options().visibleToEveryone(true))
            assertEquals(
                401,
                sendFrom(mcp, endpoint, method, mapOf(key to value), null).status,
                method,
            )
            assertEquals(
                403,
                sendFrom(mcp, endpoint, method, mapOf(key to value), CLAIMS).status,
                method,
            )
        }
    }

    @Test
    fun listsOnlyTheToolsThatTheCallerCanCall() {
        val mcp = McpFixture()
        val endpoint = mcp.endpoint(coazHard(), options())
        assertEquals(
            listOf("plain", "pub"),
            names(sendFrom(mcp, endpoint, "tools/list", emptyMap<String, Any?>(), null), "name"),
        )
        assertEquals(
            listOf("plain", "pub", "scoped"),
            names(sendFrom(mcp, endpoint, "tools/list", emptyMap<String, Any?>(), CLAIMS), "name"),
        )
        assertEquals(
            listOf("admin", "owner_team", "plain", "pub", "scoped"),
            names(sendFrom(mcp, endpoint, "tools/list", emptyMap<String, Any?>(), admin()), "name"),
        )
    }

    @Test
    fun filters() {
        val rows =
            listOf(
                listOf("prompts/list", "name", "", "ask"),
                listOf("resources/list", "uri", "", "note://hidden"),
                listOf(
                    "resources/templates/list",
                    "uriTemplate",
                    "https://files.example/{+path} note://{+rest}",
                    "https://files.example/{+path} note://{+rest} note://{id}",
                ),
            )
        for (row in rows) {
            val method = row[0]
            val key = row[1]
            val mcp = McpFixture()
            val endpoint = mcp.endpoint(coazHard(), options())
            assertEquals(
                split(row[2]),
                names(sendFrom(mcp, endpoint, method, emptyMap<String, Any?>(), CLAIMS), key),
                method,
            )
            assertEquals(
                split(row[3]),
                names(sendFrom(mcp, endpoint, method, emptyMap<String, Any?>(), admin()), key),
                method,
            )
        }
    }

    @Test
    fun filtersAListThatAStreamReplays() {
        val mcp = McpFixture()
        val opened = mcp.endpoint(todos(), options()).open(getRequest(mcp))
        val events = assertNotNull(opened.events)
        val sent = String(events.filter(listEvent(todos()).toByteArray()), Charsets.UTF_8)
        assertTrue(sent.contains("\"plain\""), sent)
        assertFalse(sent.contains("\"secret\""), sent)
    }

    @Test
    fun passesANotificationOnAStreamThatStaysOpen() {
        val mcp = McpFixture()
        val opened = mcp.endpoint(todos(), options()).open(getRequest(mcp))
        val note = "data: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/tools/list_changed\"}\n\n"
        val sent = String(assertNotNull(opened.events).filter(note.toByteArray()), Charsets.UTF_8)
        assertTrue(sent.contains("list_changed"), sent)
    }

    @Test
    fun filtersAListThatAnswersAnotherMethod() {
        for (json in listOf(false, true)) {
            val mcp = McpFixture()
            val result =
                "{\"tools\":[{\"name\":\"plain\"},{\"name\":\"secret\",\"_meta\":" +
                    Json.write(ZitadelPolicy.ofRoles("admin")) +
                    "}],\"nextCursor\":\"secret\"}"
            val whole = "{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":$result}"
            val server = todos()
            val misrouted = ZitadelMcpEndpoint.Handler { request, principal ->
                if (!request.text().contains("\"ping\"")) {
                    server.handle(request, principal)
                } else if (json) {
                    ZitadelHttpResponse.json(200, whole)
                } else {
                    ZitadelHttpResponse.of(200, "data: $whole\n\n")
                        .withHeader("content-type", "text/event-stream")
                }
            }
            val response =
                sendFrom(
                    mcp,
                    mcp.endpoint(misrouted, options()),
                    "ping",
                    emptyMap<String, Any?>(),
                    CLAIMS,
                )
            assertFalse(response.text().contains("secret"), response.text())
        }
    }

    @Test
    fun neverPassesAsAList() {
        val rows =
            listOf(
                Pair("application/json", "secret"),
                Pair(
                    "application/json",
                    "{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"x\":\"secret\"}}",
                ),
                Pair(
                    "application/json",
                    "{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"tools\":\"secret\"}}",
                ),
                Pair("text/plain", "secret"),
            )
        for ((type, body) in rows) {
            val mcp = McpFixture()
            val server = todos()
            val answering = ZitadelMcpEndpoint.Handler { request, principal ->
                if (request.text().contains("tools/list") && request.text().contains("\"id\":1,")) {
                    ZitadelHttpResponse.of(200, body).withHeader("content-type", type)
                } else {
                    server.handle(request, principal)
                }
            }
            val response =
                sendFrom(
                    mcp,
                    mcp.endpoint(answering, options()),
                    "tools/list",
                    emptyMap<String, Any?>(),
                    CLAIMS,
                )
            assertFalse(response.text().contains("secret"), response.text())
            assertTrue(response.text().contains("-32603"), response.text())
        }
    }

    @Test
    fun listsOnlyWhatTheDecisionPointAllowsAndAsksNothingAboutArguments() {
        val mcp = McpFixture()
        val policy = McpFixture.Decisions { question -> question.resource.id != "plain" }
        val endpoint = mcp.endpoint(coazHard(), options().decider(policy))
        val response = endpoint.handle(mcp.request("tools/list", emptyMap<String, Any?>(), CLAIMS))
        assertEquals(listOf("mapped", "pub", "pubmapped", "scoped"), names(response, "name"))
    }

    @Test
    fun answersAListWithAnErrorWhenTheDecisionPointIsDown() {
        val mcp = McpFixture()
        val calls = AtomicInteger()
        val endpoint =
            mcp.endpoint(
                coazHard(),
                options().decider { questions ->
                    if (calls.getAndIncrement() > 0) {
                        throw IllegalStateException("down")
                    }
                    McpFixture.Decisions.all(true).evaluate(questions)
                },
            )
        val response = endpoint.handle(mcp.request("tools/list", emptyMap<String, Any?>(), CLAIMS))
        assertTrue(response.text().contains("-32603"), response.text())
    }

    @Test
    fun returnsEveryPageOfAListAsOneWithoutACursor() {
        val mcp = McpFixture()
        val endpoint = mcp.endpoint(pages(2, null), options())
        val response = endpoint.handle(mcp.request("tools/list", emptyMap<String, Any?>(), CLAIMS))
        assertFalse(response.text().contains("nextCursor"), response.text())
        assertEquals(listOf("t0", "t1"), names(response, "name"))
    }

    @Test
    fun doesNotPassTheCursorOfAClientToTheServer() {
        val mcp = McpFixture()
        val seen = ArrayList<Any?>()
        val endpoint = mcp.endpoint(pages(2, seen), options())
        endpoint.handle(mcp.request("tools/list", mapOf("cursor" to "1"), CLAIMS))
        assertNull(seen[0])
    }

    @Test
    fun filtersListsThatAreAskedForAtOnceOnAFreshGate() {
        val mcp = McpFixture()
        val server =
            McpFixture.Server().tool("plain", null).tool("secret", ZitadelPolicy.ofRoles("admin"))
        val endpoint = mcp.endpoint(server, options())
        val request = mcp.request("tools/list", emptyMap<String, Any?>(), CLAIMS)
        val answers =
            listOf(
                CompletableFuture.supplyAsync { endpoint.handle(request) },
                CompletableFuture.supplyAsync { endpoint.handle(request) },
            )
        for (answer in answers) {
            assertEquals(listOf("plain"), names(answer.join(), "name"))
        }
    }

    @Test
    fun hasNoRulesWhenTheServerHasMorePages() {
        val rows = listOf(Pair(101, 503), Pair(100, 200))
        for ((count, status) in rows) {
            val mcp = McpFixture()
            val endpoint = mcp.endpoint(pages(count, null), options())
            val call = mcp.request("tools/call", mapOf("name" to "t0"), CLAIMS)
            assertEquals(status, endpoint.handle(call).status, count.toString())
        }
    }

    @Test
    fun readsAllPagesOfAListThatAnswersAnotherMethod() {
        val mcp = McpFixture()
        val endpoint = mcp.endpoint(pages(2, null), options())
        val response = endpoint.handle(mcp.request("ping", emptyMap<String, Any?>(), CLAIMS))
        assertEquals(listOf("t0", "t1"), names(response, "name"))
    }

    @Test
    fun listToACallerWithoutAToken() {
        val shared = Shared()
        val entries = Json.map(Json.parse(POLICY_ENTRIES))
        for (one in Json.list(Json.parse(POLICY_ANONYMOUS_LISTS))) {
            val c = Json.map(one)
            val policy = McpFixture.Decisions.all(true)
            val endpoint =
                shared.mcp.endpoint(
                    shared.entries(entries),
                    options().decider(policy).visibleToEveryone(c["visibleToEveryone"] == true),
                )
            val response = shared.send(endpoint, null, "tools/list", emptyMap<String, Any?>())
            assertEquals(sorted(c["names"]), names(response, "name"), c.toString())
        }
    }

    @Test
    fun answerCallsWithoutAToken() {
        val shared = Shared()
        val policy = McpFixture.Decisions.all(true)
        val entries = Json.map(Json.parse(POLICY_ENTRIES))
        val endpoint = shared.mcp.endpoint(shared.entries(entries), options().decider(policy))
        for (one in Json.list(Json.parse(POLICY_ANONYMOUS_CALLS))) {
            val c = Json.map(one)
            val response = shared.send(endpoint, null, "tools/call", mapOf("name" to c["name"]))
            assertEquals(asNumber(c["status"]), response.status, c.toString())
        }
        assertEquals(emptyList(), policy.asked)
    }

    @Test
    fun listsTheEntriesAfterADeniedOne() {
        val mcp = McpFixture()
        val server = McpFixture.Server()
        listOf("a", "b", "c", "d", "e").forEach { name -> server.tool(name, null) }
        val denied = listOf("b", "d")
        val endpoint =
            mcp.endpoint(
                server,
                options().decider { questions ->
                    val out = ArrayList<ZitadelAnswer>()
                    var stopped = false
                    for (question in questions) {
                        stopped = stopped || denied.contains(question.resource.id)
                        out.add(if (stopped) ZitadelAnswer.deny("no") else ZitadelAnswer.allow())
                    }
                    out
                },
            )
        val response = endpoint.handle(mcp.request("tools/list", emptyMap<String, Any?>(), CLAIMS))
        assertEquals(listOf("a", "c", "e"), names(response, "name"))
    }

    companion object {
        private val CALLERS =
            "{\"ada\":{\"team\":\"acme\",\"roles\":[],\"scopes\":[]},\"boss\":{\"team\":\"acme\",\"roles\":[\"adm" +
                "in\"],\"scopes\":[\"todos:delete\"]}}"

        private val VISIBILITY_ENTRIES =
            "{\"open\":{\"public\":true},\"plain\":null,\"admin\":{\"roles\":[\"admin\"]},\"admin_shown\":{\"role" +
                "s\":[\"admin\"],\"visibleToEveryone\":true},\"admin_hidden\":{\"roles\":[\"admin\"],\"visibleToEvery" +
                "one\":false},\"team_shown\":{\"team\":{\"required\":true},\"visibleToEveryone\":true},\"scoped\":{\"" +
                "scopes\":[\"todos:delete\"]},\"plain_shown\":{\"visibleToEveryone\":true}}"

        private val VISIBILITY_LISTS =
            "[{\"visibleToEveryone\":false,\"caller\":null,\"names\":[\"admin_shown\",\"open\",\"plain\",\"plain_" +
                "shown\",\"team_shown\"]},{\"visibleToEveryone\":false,\"caller\":\"ada\",\"names\":[\"admin_shown\"," +
                "\"open\",\"plain\",\"plain_shown\",\"scoped\",\"team_shown\"]},{\"visibleToEveryone\":false,\"caller" +
                "\":\"boss\",\"names\":[\"admin\",\"admin_hidden\",\"admin_shown\",\"open\",\"plain\",\"plain_shown\"" +
                ",\"scoped\",\"team_shown\"]},{\"visibleToEveryone\":true,\"caller\":null,\"names\":[\"admin\",\"admi" +
                "n_shown\",\"open\",\"plain\",\"plain_shown\",\"scoped\",\"team_shown\"]},{\"visibleToEveryone\":true" +
                ",\"caller\":\"ada\",\"names\":[\"admin\",\"admin_shown\",\"open\",\"plain\",\"plain_shown\",\"scoped" +
                "\",\"team_shown\"]},{\"visibleToEveryone\":true,\"caller\":\"boss\",\"names\":[\"admin\",\"admin_hid" +
                "den\",\"admin_shown\",\"open\",\"plain\",\"plain_shown\",\"scoped\",\"team_shown\"]}]"

        private val VISIBILITY_CALLS =
            "[{\"caller\":null,\"tool\":\"admin_shown\",\"status\":401},{\"caller\":null,\"tool\":\"plain_shown\"" +
                ",\"status\":401},{\"caller\":\"ada\",\"tool\":\"admin_shown\",\"status\":403},{\"caller\":\"ada\",\"" +
                "tool\":\"admin\",\"status\":403},{\"caller\":\"ada\",\"tool\":\"plain_shown\",\"status\":200},{\"cal" +
                "ler\":\"boss\",\"tool\":\"admin_shown\",\"status\":200}]"

        private val VISIBILITY_MALFORMED =
            "[{\"visibleToEveryone\":\"yes\"},{\"visibleToEveryone\":null},{\"public\":true,\"visibleToEveryone\"" +
                ":true}]"

        private val POLICY_ENTRIES =
            "{\"open\":{\"rule\":{\"public\":true}},\"plain\":{},\"mapped\":{\"mapped\":true},\"public_mapped\":{" +
                "\"rule\":{\"public\":true},\"mapped\":true},\"mapped_shown\":{\"rule\":{\"visibleToEveryone\":true}," +
                "\"mapped\":true},\"admin\":{\"rule\":{\"roles\":[\"admin\"]}},\"admin_shown\":{\"rule\":{\"roles\":[" +
                "\"admin\"],\"visibleToEveryone\":true}},\"plain_hidden\":{\"rule\":{\"visibleToEveryone\":false}}}"

        private val POLICY_ANONYMOUS_LISTS =
            "[{\"visibleToEveryone\":false,\"names\":[\"admin_shown\",\"mapped_shown\",\"open\",\"plain\"]},{\"vi" +
                "sibleToEveryone\":true,\"names\":[\"admin\",\"admin_shown\",\"mapped\",\"mapped_shown\",\"open\",\"p" +
                "lain\",\"public_mapped\"]}]"

        private val POLICY_ANONYMOUS_CALLS =
            "[{\"name\":\"plain\",\"status\":401},{\"name\":\"mapped\",\"status\":401},{\"name\":\"public_mapped" +
                "\",\"status\":401},{\"name\":\"mapped_shown\",\"status\":401},{\"name\":\"open\",\"status\":200}]"

        private val CLAIMS: Map<String, Any?> = emptyMap()

        private val MAPPING: Map<String, Any?> = mapping("can_use", "thing", "one")

        private fun admin(): Map<String, Any?> {
            val claims = LinkedHashMap<String, Any?>(TEAM)
            claims.putAll(ADMIN)
            return claims
        }

        private fun split(text: String): List<String> =
            if (text.isEmpty()) emptyList() else text.split(" ")

        private fun sorted(value: Any?): List<String> = Json.texts(value).sorted()

        private fun asNumber(value: Any?): Int? = (value as? Number)?.toInt()

        private fun sendFrom(
            mcp: McpFixture,
            endpoint: ZitadelMcpEndpoint,
            method: String,
            params: Any?,
            claims: Map<String, Any?>?,
        ): ZitadelHttpResponse = endpoint.handle(mcp.request(method, params, claims))

        private fun getRequest(mcp: McpFixture): ZitadelHttpRequest =
            ZitadelHttpRequest.get(URL)
                .withHeader("host", "mcp.example.com")
                .withHeader("authorization", "Bearer " + mcp.token(emptyMap()))

        private fun overlap(everyone: Boolean?): Map<String, Any?> {
            val builder = ZitadelPolicy.builder().roles("admin")
            if (everyone != null) {
                builder.visibleToEveryone(everyone)
            }
            return builder.meta()
        }

        private fun visible(): McpFixture.Server {
            val server = McpFixture.Server()
            for (name in listOf("shown", "hidden", "unset")) {
                val builder = ZitadelPolicy.builder().roles("admin")
                if (name != "unset") {
                    builder.visibleToEveryone(name == "shown")
                }
                val meta = builder.meta()
                server
                    .tool(name, meta)
                    .prompt(name, meta)
                    .resource("note://$name", meta)
                    .template("$name://{id}", meta)
            }
            return server
        }

        private fun todos(): McpFixture.Server =
            McpFixture.Server().tool("plain", null).tool("secret", ZitadelPolicy.ofRoles("admin"))

        private fun listEvent(server: McpFixture.Server): String {
            val list = server.handle(post(message("tools/list", emptyMap<String, Any?>())), null)
            return "event: message\r\ndata: " + list.text() + "\r\n\r\n"
        }

        private fun coazHard(): McpFixture.Server {
            val mapped = mapping("refund", "invoice", "1")
            val pubmapped =
                LinkedHashMap<String, Any?>(ZitadelPolicy.builder().isPublic(true).meta())
            pubmapped.putAll(mapped)
            val admin = ZitadelPolicy.ofRoles("admin")
            val open = ZitadelPolicy.builder().isPublic(true).meta()
            return McpFixture.Server()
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

        private fun pages(count: Int, seen: MutableList<Any?>?): ZitadelMcpEndpoint.Handler {
            val fields =
                mapOf(
                    "tools/list" to "tools",
                    "prompts/list" to "prompts",
                    "resources/list" to "resources",
                    "resources/templates/list" to "resourceTemplates",
                )
            return ZitadelMcpEndpoint.Handler { request, _ ->
                val msg = Json.map(Json.parse(request.text()))
                val field = fields[msg["method"].toString()]
                val cursor = Json.map(msg["params"])["cursor"]
                val at =
                    if (cursor == null) 0
                    else (cursor as? String ?: error("cursor is not text")).toInt()
                val result = LinkedHashMap<String, Any?>()
                if (field == null) {
                    result["tools"] = listOf(mapOf("name" to "t0"))
                    result["nextCursor"] = "1"
                } else {
                    if (seen != null && asNumber(msg["id"]) == 1) {
                        seen.add(cursor)
                    }
                    result[field] =
                        if (field == "tools") listOf(mapOf("name" to "t$at")) else emptyList<Any?>()
                    if (field == "tools" && at + 1 < count) {
                        result["nextCursor"] = (at + 1).toString()
                    }
                }
                ZitadelHttpResponse.json(
                    200,
                    Json.write(Json.of("jsonrpc", "2.0", "id", msg["id"], "result", result)),
                )
            }
        }
    }
}
