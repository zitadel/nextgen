package com.zitadel.auth.authzen

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.dialect.ZitadelV4Dialect
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Json
import com.zitadel.auth.jose.TestKeys
import com.zitadel.auth.permission.ZitadelAction
import com.zitadel.auth.permission.ZitadelAnswer
import com.zitadel.auth.permission.ZitadelObjectRef
import com.zitadel.auth.permission.ZitadelQuestion
import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.proof.ZitadelDPoPSender
import com.zitadel.auth.proof.ZitadelProofSender
import com.zitadel.auth.testkit.ZitadelFakeUser
import com.zitadel.auth.testkit.ZitadelFixedClock
import com.zitadel.auth.token.ZitadelTokenSource
import java.time.Duration
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNotNull

internal class AuthZenDeciderTest {
    private val requests = mutableListOf<ZitadelHttpRequest>()
    private lateinit var answer: (ZitadelHttpRequest) -> ZitadelHttpResponse

    private val http = ZitadelHttp { request, _ ->
        requests.add(request)
        answer(request)
    }

    private val principal =
        ZitadelFakeUser.session(ZitadelFixedClock(1_800_000_000L))
            .build()
            .principal(ZitadelV4Dialect())

    private val asked =
        ZitadelQuestion(principal, ZitadelAction.of("read"), ZitadelObjectRef("doc", "1"), null)

    @Test
    fun asksOneQuestionAndReadsTheDecision() {
        assertEquals(listOf(true), allowed(answering("{\"decision\":true}").evaluate(ONE)))
        assertEquals("https://pdp.example/access/v1/evaluation", url(0))
    }

    @Test
    fun asksSeveralQuestionsInOneCall() {
        assertEquals(listOf(true, false), allowed(answering(decision(true, false)).evaluate(TWO)))
        assertEquals("https://pdp.example/access/v1/evaluations", url(0))
    }

    @Test
    fun encodesIdsForOpenFGA() {
        val rows =
            listOf(
                "u:1" to "u%3A1",
                "a b\u00a0\ufeff\u001c:" to "a%20b%C2%A0%EF%BB%BF\u001c%3A",
            )
        for ((id, encoded) in rows) {
            requests.clear()
            answer = { json("{\"decision\":false}") }
            decider(ISSUER, "https://pdp.example", ZitadelIdEncoding.OPENFGA, null, null)
                .evaluate(
                    listOf(
                        ZitadelEvaluation(
                            ZitadelEntity("identity", id),
                            "read",
                            QUESTION.resource,
                            emptyMap(),
                        ),
                    ),
                )
            assertEquals(encoded, Json.map(sent("subject"))["id"])
        }
    }

    @Test
    fun asksOneByOneWhereTheServerHasNoPluralAddress() {
        val decider = answering("")
        answer = { request ->
            if (request.url.path.endsWith("evaluations")) {
                ZitadelHttpResponse.of(404)
            } else {
                json("{\"decision\":true}")
            }
        }
        assertEquals(listOf(true, true), allowed(decider.evaluate(TWO)))
        assertEquals(3, requests.size)
    }

    @Test
    fun readsAYesAndThenANoAsARefusalOfTheRest() {
        val decider = answering(decision(true, false))
        assertEquals(
            listOf(true, false, false),
            allowed(decider.evaluate(listOf(QUESTION, QUESTION, QUESTION))),
        )
    }

    @Test
    fun failsOnAnythingButABooleanDecisionPerQuestion() {
        val bodies =
            listOf(
                "{\"evaluations\":[{\"decision\":\"true\"},{\"decision\":true}]}",
                "{\"evaluations\":[]}",
                "\"x\"",
            )
        for (body in bodies) {
            val decider = answering(body)
            assertFailsWith<ZitadelAuthException> { decider.evaluate(TWO) }
        }
    }

    @Test
    fun limitsTheNumberOfQuestionsAndRequiresHttps() {
        val limited = decider(ISSUER, "https://pdp.example", null, 1, null)
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, refused { limited.evaluate(TWO) })
        assertEquals(
            ZitadelErrorCode.CONFIG_INVALID,
            refused { decider(ISSUER, "http://pdp.example", null, null, null) },
        )
    }

    @Test
    fun refusesTheLongerAnswer() {
        val rows = listOf(Triple(true, true, false), Triple(true, true, true))
        for ((first, second, third) in rows) {
            val decider = answering(decision(first, second, third))
            assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, refused { decider.evaluate(TWO) })
        }
    }

    @Test
    fun failsClosedFor() {
        val rows =
            listOf(
                500 to "{}",
                301 to "",
                302 to "",
                303 to "",
                307 to "",
                308 to "",
                201 to "{\"decision\":true}",
                200 to "{}",
                200 to "{\"decision\":\"true\"}",
                200 to "yes",
            )
        for ((status, body) in rows) {
            val decider = answering("")
            answer = { ZitadelHttpResponse.json(status, body) }
            assertFailsWith<ZitadelAuthException> { decider.evaluate(ONE) }
        }
    }

    @Test
    fun takesAShortAnswerThatEndsWithANoOnlyForMCPCalls() {
        val decider = answering(decision(false))
        assertEquals(listOf(false, false), allowed(decider.evaluate(TWO)))
        assertEquals(mapOf("evaluations_semantic" to "deny_on_first_deny"), sent("options"))
    }

    @Test
    fun asksForEveryAnswerOfADecision() {
        val decider = answering(decision(true, false))
        assertEquals(listOf(true, false), allowed(decider.decide(listOf(asked, asked))))
        assertEquals(mapOf("evaluations_semantic" to "execute_all"), sent("options"))
    }

    @Test
    fun refusesAShortAnswerToADecision() {
        val decider = answering(decision(false))
        assertFailsWith<ZitadelAuthException> { decider.decide(listOf(asked, asked)) }
    }

    @Test
    fun refusesADecisionWithoutAnObject() {
        val decider = answering("{\"decision\":true}")
        val question = ZitadelQuestion(principal, ZitadelAction.of("read"), null, null)
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, refused { decider.decide(listOf(question)) })
    }

    @Test
    fun failsWithoutADecisionPoint() {
        answer = { json("{}") }
        val decider = decider(ISSUER, null, null, null, null)
        assertFailsWith<ZitadelAuthException> { decider.evaluate(ONE) }
    }

    @Test
    fun findsTheEndpoints() {
        val rows =
            listOf(
                "https://a.example" to "https://a.example/.well-known/authzen-configuration",
                "https://a.example/" to "https://a.example/.well-known/authzen-configuration",
                "https://a.example/tenant1" to
                    "https://a.example/.well-known/authzen-configuration/tenant1",
                "https://a.example/tenant1/" to
                    "https://a.example/.well-known/authzen-configuration/tenant1",
            )
        for ((issuer, address) in rows) {
            requests.clear()
            val decider =
                discovering(
                    issuer,
                    mapOf(
                        "policy_decision_point" to issuer,
                        "access_evaluation_endpoint" to ENDPOINT,
                    ),
                )
            assertEquals(0, requests.size)
            decider.evaluate(ONE)
            decider.evaluate(TWO)
            assertEquals(
                listOf(address, ENDPOINT, ENDPOINT, ENDPOINT),
                requests.map { it.url.toString() },
            )
        }
    }

    @Test
    fun refusesTheMetadata() {
        val rows =
            listOf(
                "https://other.example" to ENDPOINT,
                "https://a.example" to null,
                "https://a.example" to "http://pdp.example",
            )
        for ((point, one) in rows) {
            requests.clear()
            val document: Map<String, Any?> =
                if (one == null) {
                    mapOf("policy_decision_point" to point)
                } else {
                    mapOf("policy_decision_point" to point, "access_evaluation_endpoint" to one)
                }
            val decider = discovering(ISSUER, document)
            assertEquals(ZitadelErrorCode.CONFIG_INVALID, refused { decider.evaluate(ONE) })
            assertEquals(1, requests.size)
        }
    }

    @Test
    fun refusesTheEndpoint() {
        val addresses = listOf("http://localhost:x@evil.example.com", "https://a@pdp.example")
        for (address in addresses) {
            assertEquals(
                ZitadelErrorCode.CONFIG_INVALID,
                refused { decider(ISSUER, address, null, null, null) },
            )
        }
    }

    @Test
    fun refusesAnAnswer() {
        val bodies =
            listOf(
                "more after the answer" to "{\"decision\":true}{\"decision\":false}",
                "too large" to "{\"decision\":true,\"context\":\"" + "a".repeat(2 shl 20) + "\"}",
                "cut off" to "{\"decision\":true}" + " ".repeat(2 shl 20) + "x",
            )
        for ((flaw, body) in bodies) {
            val decider = answering(body)
            assertEquals(
                ZitadelErrorCode.SERVER_UNAVAILABLE,
                refused(flaw) { decider.evaluate(ONE) },
                flaw,
            )
        }
    }

    @Test
    fun asksForEveryAnswer() {
        val decider = answering(decision(true, false))
        assertEquals(listOf(true, false), allowed(decider.evaluateAll(TWO)))
        assertEquals(mapOf("evaluations_semantic" to "execute_all"), sent("options"))
    }

    @Test
    fun sendsTheDPoPSchemeAndAProof() {
        val sender = ZitadelDPoPSender(TestKeys.signer())
        val token =
            object : ZitadelTokenSource {
                override fun token(): ZitadelAccessToken = ZitadelAccessToken.of("at")

                override fun proof(): ZitadelProofSender = sender
            }
        answer = { json("{\"decision\":true}") }
        val decider = decider(ISSUER, "https://pdp.example", null, null, token)
        assertEquals(listOf(true), allowed(decider.decide(listOf(asked))))
        assertEquals("DPoP at", requests[0].header("authorization"))
        assertNotNull(requests[0].header("dpop"))
    }

    private fun json(body: String): ZitadelHttpResponse = ZitadelHttpResponse.json(200, body)

    private fun decision(vararg decisions: Boolean): String =
        Json.write(mapOf("evaluations" to decisions.map { mapOf("decision" to it) }))

    private fun decider(
        issuer: String,
        endpoint: String?,
        encoding: ZitadelIdEncoding?,
        max: Int?,
        token: ZitadelTokenSource?,
    ): ZitadelAuthZenDecider =
        ZitadelAuthZenDecider(
            ZitadelAuthZenDecider.Source(issuer, http, Duration.ofSeconds(1), null),
            ZitadelAuthZenDecider.Options(endpoint, token, max, encoding, null),
        )

    private fun answering(body: String): ZitadelAuthZenDecider {
        answer = { json(body) }
        return decider(ISSUER, "https://pdp.example", null, null, null)
    }

    private fun discovering(issuer: String, document: Map<String, Any?>): ZitadelAuthZenDecider {
        answer = { request ->
            if (request.url.toString().contains("authzen-configuration")) {
                json(Json.write(document))
            } else {
                json("{\"decision\":true}")
            }
        }
        return decider(issuer, null, null, null, null)
    }

    private fun url(call: Int): String = requests[call].url.toString()

    private fun sent(member: String): Any? = Json.`object`(requests[0].text())[member]

    private fun allowed(answers: List<ZitadelAnswer>): List<Boolean> = answers.map { it.allowed }

    private fun refused(run: () -> Unit): ZitadelErrorCode =
        assertFailsWith<ZitadelAuthException>(block = run).code()

    private fun refused(message: String, run: () -> Unit): ZitadelErrorCode =
        assertFailsWith<ZitadelAuthException>(message, run).code()

    private companion object {
        const val ISSUER = "https://a.example"
        const val ENDPOINT = "https://pdp.example/v1/one"

        val QUESTION =
            ZitadelEvaluation(
                ZitadelEntity("identity", "u:1"),
                "read",
                ZitadelEntity("doc", "1"),
                emptyMap(),
            )
        val ONE = listOf(QUESTION)
        val TWO = listOf(QUESTION, QUESTION)
    }
}
