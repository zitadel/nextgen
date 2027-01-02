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
        "\":{\"com.zitadel/access\":{\"scopes\":[\"todos:read\",\"todos:write\"]}}},{\"name\":\"create public\"," +
        "\"create\":{\"public\":true},\"meta\":{\"com.zitadel/access\":{\"public\":true}}},{" +
        "\"name\":\"create with callers and visibility\",\"create\":{\"scopes\":[\"a\"],\"callers\":[\"user\"]," +
        "\"visibleToEveryone\":true},\"meta\":{\"com.zitadel/access\":{\"scopes\":[\"a\"],\"callers\":[\"user\"]," +
        "\"visibleToEveryone\":true}}},{\"name\":\"create with nothing\",\"create\":{},\"meta\":{}}]"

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
        }
    }
}
