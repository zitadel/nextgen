package com.zitadel.auth.authzen

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.internal.Json
import com.zitadel.auth.policy.ZitadelPolicy
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

internal class ExpressionTest {
    private val cel = ZitadelCelSubset()
    private val token: Map<String, Any?> = mapOf("sub" to "u")
    private val params: Any? = mapOf("arguments" to mapOf("id" to "7", "list" to listOf(1)))

    @Test
    fun fills() {
        val rows =
            listOf(
                "\$token.sub" to "u",
                "\$params.arguments.id" to "7",
                "literal" to "literal",
                "\$\$x" to "\$x",
            )
        for ((expression, value) in rows) {
            assertEquals(
                ZitadelExpressionEvaluator.Found(true, value),
                cel.evaluate(expression, token, params),
            )
        }
    }

    @Test
    fun leavesAMissingOptionalKeyOut() {
        assertFalse(cel.evaluate("\$token.?client_id", token, params).present)
    }

    @Test
    fun refuses() {
        val expressions =
            listOf(
                "\$token.missing",
                "\$token.constructor",
                "\$other.x",
                "\$token.sub + 'x'",
                "\$params.arguments.list[0]",
            )
        for (expression in expressions) {
            val error =
                assertFailsWith<ZitadelAuthException> { cel.evaluate(expression, token, params) }
            assertTrue(error.message.orEmpty().contains("expression"), error.message)
        }
    }

    @Test
    fun buildsTheMetaKey() {
        assertTrue(
            ZitadelPolicy.coazOf("refund", "invoice", "\$params.arguments.id")
                .containsKey(ZitadelPolicy.COAZ_KEY),
        )
    }

    @Test
    fun answersTheSharedExpressions() {
        val file = Json.`object`(COAZ)
        val shared = Json.map(file["token"])
        for (one in Json.list(file["expressions"])) {
            val c = Json.map(one)
            val found = cel.evaluate("\$" + c["expression"], shared, file["params"])
            if (c["absent"] == true) {
                assertFalse(found.present, Json.text(c["expression"]))
            } else {
                assertEquals(
                    Json.write(c["value"]),
                    Json.write(found.value),
                    Json.text(c["expression"]),
                )
            }
        }
        for (one in Json.list(file["refused"])) {
            val refused = assertNotNull(one as? String)
            assertFailsWith<RuntimeException>(refused) {
                cel.evaluate("\$" + refused, shared, file["params"])
            }
        }
    }

    private companion object {
        const val COAZ =
            "{\"token\":{\"sub\":\"ada\",\"aud\":[\"x\"]},\"params\":{\"name\":\"refund\",\"arguments\":{\"invoic" +
                "eId\":\"7\",\"amount\":2}},\"expressions\":[{\"expression\":\"token.sub\",\"value\":\"ada\"}," +
                "{\"expression\":\"params.arguments.invoiceId\",\"value\":\"7\"}," +
                "{\"expression\":\"params.arguments.amount\",\"value\":2}," +
                "{\"expression\":\"params.name\",\"value\":\"refund\"}," +
                "{\"expression\":\"'text'\",\"value\":\"text\"}," +
                "{\"expression\":\"12\",\"value\":12},{\"expression\":\"true\",\"value\":true}," +
                "{\"expression\":\"token.?client_id\",\"absent\":true}],\"refused\":[\"token.client_id\"," +
                "\"size(token.sub)\",\"token.sub + 'a'\",\"other.x\",\"token\",\"params.arguments.invoiceId.more\"]," +
                "\"mapping\":{\"net.openid.authzen/coaz-mcp\":{\"evaluation\":{\"subject\":{\"type\":\"identity\"," +
                "\"id\":\"\$token.sub\"},\"action\":{\"name\":\"can_refund\"},\"resource\":{\"type\":\"invoice\"," +
                "\"id\":\"\$params.arguments.invoiceId\"},\"context\":{\"agent\":\"\$token.?nothing\"," +
                "\"amount\":\"\$params.arguments.amount\",\"literal\":\"\$\$5\"}}}}," +
                "\"evaluation\":{\"subject\":{\"type\":\"identity\",\"id\":\"ada\"}," +
                "\"action\":{\"name\":\"can_refund\"}," +
                "\"resource\":{\"type\":\"invoice\",\"id\":\"7\"},\"context\":{\"amount\":2,\"literal\":\"\$5\"}}}"
    }
}
