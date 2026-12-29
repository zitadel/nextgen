package com.zitadel.auth.policy

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.internal.Json
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull

private const val MCP_MALFORMED_RULES =
    "[{\"rols\":[\"a\"]},{\"public\":\"false\"},{\"roles\":[\"\"]},{\"login\":{\"maxAgeSeconds\":0}},{\"c" +
        "allers\":[]},{\"callers\":[\"robot\"]},{\"public\":true,\"roles\":[\"a\"]},\"public\",null]"

private const val POLICY_CASES =
    "[{\"name\":\"roles\",\"helper\":{\"roles\":[\"admin\"]},\"meta\":{\"com.zitadel/access\":{\"roles\":" +
        "[\"admin\"]}}},{\"name\":\"scopes\",\"helper\":{\"scopes\":[\"todos:read\",\"todos:write\"]},\"meta" +
        "\":{\"com.zitadel/access\":{\"scopes\":[\"todos:read\",\"todos:write\"]}}},{\"name\":\"coaz with arg" +
        "\",\"helper\":{\"coaz\":[\"can_delete\",\"list\",{\"arg\":\"listId\"}]},\"meta\":{\"net.openid.authz" +
        "en/coaz-mcp\":{\"evaluation\":{\"subject\":{\"type\":\"identity\",\"id\":\"\$token.sub\"},\"action\":" +
        "{\"name\":\"can_delete\"},\"resource\":{\"type\":\"list\",\"id\":\"\$params.arguments.listId\"}}}}},{" +
        "\"name\":\"coaz with a literal ID\",\"helper\":{\"coaz\":[\"can_read\",\"list\",\"groceries\"]},\"me" +
        "ta\":{\"net.openid.authzen/coaz-mcp\":{\"evaluation\":{\"subject\":{\"type\":\"identity\",\"id\":\"\$" +
        "token.sub\"},\"action\":{\"name\":\"can_read\"},\"resource\":{\"type\":\"list\",\"id\":\"groceries\"" +
        "}}}}},{\"name\":\"create with roles and coaz\",\"create\":{\"roles\":[\"admin\"],\"coaz\":[{\"action" +
        "\":\"can_delete\",\"resource\":{\"type\":\"list\",\"id\":{\"arg\":\"listId\"}}}]},\"meta\":{\"com.zi" +
        "tadel/access\":{\"roles\":[\"admin\"]},\"net.openid.authzen/coaz-mcp\":{\"evaluation\":{\"subject\":" +
        "{\"type\":\"identity\",\"id\":\"\$token.sub\"},\"action\":{\"name\":\"can_delete\"},\"resource\":{\"t" +
        "ype\":\"list\",\"id\":\"\$params.arguments.listId\"}}}}},{\"name\":\"create with context\",\"create\"" +
        ":{\"coaz\":[{\"action\":\"can_delete\",\"resource\":{\"type\":\"list\",\"id\":{\"arg\":\"listId\"}}," +
        "\"context\":{\"reason\":\"cleanup\"}}]},\"meta\":{\"net.openid.authzen/coaz-mcp\":{\"evaluation\":{" +
        "\"subject\":{\"type\":\"identity\",\"id\":\"\$token.sub\"},\"action\":{\"name\":\"can_delete\"},\"res" +
        "ource\":{\"type\":\"list\",\"id\":\"\$params.arguments.listId\"},\"context\":{\"reason\":\"cleanup\"}" +
        "}}}},{\"name\":\"create public\",\"create\":{\"public\":true},\"meta\":{\"com.zitadel/access\":{\"pu" +
        "blic\":true}}},{\"name\":\"create with callers and visibility\",\"create\":{\"scopes\":[\"a\"],\"cal" +
        "lers\":[\"user\"],\"visibleToEveryone\":true},\"meta\":{\"com.zitadel/access\":{\"scopes\":[\"a\"]," +
        "\"callers\":[\"user\"],\"visibleToEveryone\":true}}},{\"name\":\"create with two questions\",\"creat" +
        "e\":{\"coaz\":[{\"action\":\"can_read\",\"resource\":{\"type\":\"list\",\"id\":{\"arg\":\"listId\"}}" +
        "},{\"action\":\"can_delete\",\"resource\":{\"type\":\"list\",\"id\":{\"arg\":\"listId\"}}}]},\"meta" +
        "\":{\"net.openid.authzen/coaz-mcp\":{\"subject\":{\"type\":\"identity\",\"id\":\"\$token.sub\"},\"eva" +
        "luations\":[{\"action\":{\"name\":\"can_read\"},\"resource\":{\"type\":\"list\",\"id\":\"\$params.arg" +
        "uments.listId\"}},{\"action\":{\"name\":\"can_delete\"},\"resource\":{\"type\":\"list\",\"id\":\"\$pa" +
        "rams.arguments.listId\"}}]}}},{\"name\":\"create with nothing\",\"create\":{},\"meta\":{}}]"

private fun refused(json: String) {
    val error =
        assertFailsWith<ZitadelAuthException>(json) { ZitadelPolicy.parse(Json.parse(json)) }
    assertEquals("access", error.field())
}

private fun assertSame(want: Any?, got: Any?, message: Any?) {
    assertEquals(Json.parse(Json.write(want)), Json.parse(Json.write(got)), message.toString())
}

internal class PolicyTest {
    @Test
    fun writesTheWireForm() {
        val meta =
            ZitadelPolicy.builder().roles("admin").team(ZitadelTeamRule(null, "team_id")).meta()
        val want = mapOf("roles" to listOf("admin"), "team" to mapOf("argument" to "team_id"))
        assertSame(mapOf(ZitadelPolicy.ACCESS_KEY to want), meta, "meta")
    }

    @Test
    fun refusesTheMalformedRule() {
        val rules =
            listOf(
                "{\"public\":true,\"scopes\":[\"a\"]}",
                "{\"visibleToEveryone\":\"yes\"}",
                "{\"public\":true,\"visibleToEveryone\":true}",
                "{\"public\":\"false\"}",
                "{\"other\":1}",
                "{\"scopes\":[\"\"]}",
                "{\"callers\":[]}",
                "{\"callers\":[\"robot\"]}",
                "{\"login\":{\"maxAgeSeconds\":0}}",
                "{\"team\":{\"name\":\"x\"}}",
                "\"text\"",
            )
        for (rule in rules) {
            refused(rule)
        }
    }

    @Test
    fun refusesTheSharedMalformedRules() {
        val rules = Json.list(Json.parse(MCP_MALFORMED_RULES))
        for ((i, rule) in rules.withIndex()) {
            assertFailsWith<RuntimeException>(i.toString()) { ZitadelPolicy.parse(rule) }
        }
    }

    @Test
    fun writesAndReadsIt() {
        val written = ZitadelPolicy.builder().proof(ZitadelProof.DPOP).meta()
        assertSame(mapOf(ZitadelPolicy.ACCESS_KEY to mapOf("proof" to "dpop")), written, "meta")
        assertEquals(
            ZitadelProof.DPOP,
            ZitadelPolicy.parse(written[ZitadelPolicy.ACCESS_KEY]).proof,
        )
    }

    @Test
    fun refusesTheProof() {
        for (proof in listOf("\"mtls\"", "\"\"", "\"DPoP\"", "true", "null")) {
            refused("{\"proof\":" + proof + "}")
        }
    }

    @Test
    fun refusesAPublicRuleWithAProof() {
        refused("{\"public\":true,\"proof\":\"dpop\"}")
    }

    @Test
    fun writeAndReadTheSharedMetadata() {
        for (one in Json.list(Json.parse(POLICY_CASES))) {
            val c = Json.map(one)
            val meta = Json.map(c["meta"])
            val access = meta[ZitadelPolicy.ACCESS_KEY]
            if (access != null) {
                assertNull(
                    runCatching { ZitadelPolicy.parse(access) }.exceptionOrNull(),
                    Json.text(c["name"]),
                )
            }
            val helper = Json.map(c["helper"])
            if (helper.containsKey("roles") && helper.size == 1) {
                assertSame(
                    meta,
                    ZitadelPolicy.ofRoles(*Json.texts(helper["roles"]).toTypedArray()),
                    meta,
                )
            }
            if (helper.containsKey("scopes") && helper.size == 1) {
                assertSame(
                    meta,
                    ZitadelPolicy.ofScopes(*Json.texts(helper["scopes"]).toTypedArray()),
                    meta,
                )
            }
            val coaz = helper["coaz"]
            if (coaz is List<*>) {
                val third = coaz[2]
                val id =
                    if (third is Map<*, *>) {
                        ZitadelPolicy.arg(checkNotNull(Json.map(third)["arg"] as? String))
                    } else {
                        checkNotNull(third as? String)
                    }
                val action = checkNotNull(coaz[0] as? String)
                val type = checkNotNull(coaz[1] as? String)
                assertSame(meta, ZitadelPolicy.coazOf(action, type, id), meta)
            }
        }
    }
}
