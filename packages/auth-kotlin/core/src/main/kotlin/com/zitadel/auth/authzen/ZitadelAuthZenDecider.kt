package com.zitadel.auth.authzen

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.permission.ZitadelAnswer
import com.zitadel.auth.permission.ZitadelDecider
import com.zitadel.auth.permission.ZitadelQuestion
import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.token.ZitadelAuthorizedClient
import com.zitadel.auth.token.ZitadelTokenSource
import java.io.IOException
import java.net.URI
import java.nio.charset.StandardCharsets
import java.time.Duration
import java.util.function.Supplier

/**
 * Asks an AuthZEN 1.0 policy decision point. It fails closed: a missing, malformed or refused
 * answer is an error, and a question is never allowed by default. The decision point is found once
 * from the issuer's `/.well-known/authzen-configuration`, unless an endpoint is given in the
 * options. The endpoint must be https and must not carry user information, and a decision that is
 * not a boolean is a server error.
 */
class ZitadelAuthZenDecider(private val source: Source, private val options: Options) :
    ZitadelDecider, ZitadelCoazEvaluator {
    /**
     * Where the decision point is and how to reach it. [serviceTokenSource] may be null, and then
     * the requests carry no token of the service.
     */
    class Source(
        val issuer: String,
        val http: ZitadelHttp,
        val timeout: Duration,
        val serviceTokenSource: Supplier<ZitadelTokenSource>?,
    )

    /**
     * The options of the decider. Every member may be null, which means the default: the discovered
     * endpoint, no token of its own, 20 questions at most, no ID encoding and the timeout of the
     * source.
     */
    data class Options(
        val endpoint: String?,
        val tokenSource: ZitadelTokenSource?,
        val maxEvaluations: Int?,
        val idEncoding: ZitadelIdEncoding?,
        val timeout: Duration?,
    ) {
        companion object {
            /** The options with every member left to its default. */
            fun defaults(): Options = Options(null, null, null, null, null)
        }
    }

    private data class Endpoints(val one: String, val all: String?)

    @Volatile private var endpoints: Endpoints? = null

    init {
        val given = options.endpoint
        if (given != null && !endpoint(given)) {
            throw ZitadelAuthException.config("endpoint")
        }
        val maximum = options.maxEvaluations
        if (maximum != null && maximum < 1) {
            throw ZitadelAuthException.config("maxEvaluations")
        }
    }

    /** Maps each question to an AuthZEN evaluation and stops at the first denial. */
    override fun decide(questions: List<ZitadelQuestion>): List<ZitadelAnswer> =
        evaluateAll(
            questions.map { q ->
                if (q.subject.kind() != "action" || q.`object` == null) {
                    throw ZitadelAuthException.config("decider")
                }
                val team = q.team
                ZitadelEvaluation(
                    ZitadelEntity("identity", q.principal.id.value),
                    q.subject.value,
                    ZitadelEntity(q.`object`.type, q.`object`.id),
                    if (team == null) emptyMap() else mapOf("team" to team.value),
                )
            },
        )

    /** Asks the decision point, and stops at the first denial. */
    override fun evaluate(questions: List<ZitadelEvaluation>): List<ZitadelAnswer> =
        ask("deny_on_first_deny", questions)

    /** Asks the decision point for every question, and does not stop at a denial. */
    fun evaluateAll(questions: List<ZitadelEvaluation>): List<ZitadelAnswer> =
        ask("execute_all", questions)

    private fun entity(entity: ZitadelEntity): Map<String, Any> =
        Json.of("type", encode(entity.type), "id", encode(entity.id))

    private fun encode(value: String): String {
        if (options.idEncoding != ZitadelIdEncoding.OPENFGA) {
            return value
        }
        val out = StringBuilder()
        value.codePoints().forEach { c ->
            if (c == ':'.code || c == '#'.code || c == '@'.code || c == '%'.code || isSpace(c)) {
                for (b in String(Character.toChars(c)).toByteArray(StandardCharsets.UTF_8)) {
                    out.append("%%%02X".format(b.toInt() and 0xff))
                }
            } else {
                out.appendCodePoint(c)
            }
        }
        return out.toString()
    }

    private fun ask(semantic: String, questions: List<ZitadelEvaluation>): List<ZitadelAnswer> {
        if (questions.isEmpty()) {
            return emptyList()
        }
        if (questions.size > (options.maxEvaluations ?: 20)) {
            throw ZitadelAuthException.config("maxEvaluations")
        }
        val evaluations: List<Map<String, Any>> = questions.map { q ->
            Json.of(
                "subject",
                entity(q.subject),
                "action",
                mapOf("name" to q.action),
                "resource",
                entity(q.resource),
                "context",
                q.context ?: emptyMap<String, Any?>(),
            )
        }
        val found = find()
        val all = found.all
        if (evaluations.size > 1 && all != null) {
            val body =
                call(
                    all,
                    Json.of(
                        "evaluations",
                        evaluations,
                        "options",
                        mapOf("evaluations_semantic" to semantic),
                    ),
                    true,
                )
            if (body != null) {
                val answers = Json.list(body["evaluations"]).map { answerOf(it) }
                val stopped =
                    semantic == "deny_on_first_deny" &&
                        answers.isNotEmpty() &&
                        !answers.last().allowed
                if (answers.size > questions.size || (answers.size < questions.size && !stopped)) {
                    throw ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE)
                }
                val out = answers.toMutableList()
                while (out.size < questions.size) {
                    out.add(ZitadelAnswer(false, null))
                }
                return out
            }
        }
        return evaluations.map { one -> answerOf(call(found.one, one, false)) }
    }

    private fun find(): Endpoints {
        val given = options.endpoint
        if (given != null) {
            val base = given.removeSuffix("/")
            return Endpoints(base + "/access/v1/evaluation", base + "/access/v1/evaluations")
        }
        val known = endpoints
        if (known != null) {
            return known
        }
        val issuer = source.issuer
        val url = URI.create(issuer)
        val document =
            call(
                Urls.origin(url) +
                    "/.well-known/authzen-configuration" +
                    Urls.path(url).removeSuffix("/"),
                null,
                false,
            ) ?: throw ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE)
        val point = document["policy_decision_point"] as? String
        if (point == null || point.removeSuffix("/") != issuer.removeSuffix("/")) {
            throw ZitadelAuthException.config("policy_decision_point")
        }
        val one = document["access_evaluation_endpoint"]
        val all = document["access_evaluations_endpoint"]
        val oneUrl = one as? String
        val allUrl = all as? String
        if (
            oneUrl == null ||
                !endpoint(oneUrl) ||
                (all != null && (allUrl == null || !endpoint(allUrl)))
        ) {
            throw ZitadelAuthException.config("authzen configuration")
        }
        val found = Endpoints(oneUrl, allUrl)
        endpoints = found
        return found
    }

    /**
     * A POST with the JSON [body], or a GET without a body when [body] is null. It returns null for
     * a 404 on an optional endpoint. The token is sent as a bearer token, or with a proof when the
     * token source has one. A redirect is not followed, and a body that is not an object is a
     * refusal.
     */
    private fun call(url: String, body: Any?, optional: Boolean): Map<String, Any?>? {
        val token: ZitadelTokenSource? = options.tokenSource ?: source.serviceTokenSource?.get()
        var request =
            ZitadelHttpRequest.of(if (body == null) "GET" else "POST", url)
                .withHeader("accept", "application/json")
        var http: ZitadelHttp = source.http
        if (body != null) {
            request =
                request.withHeader("content-type", "application/json").withBody(Json.write(body))
            if (token != null && token.proof() != null) {
                http = ZitadelAuthorizedClient(token, http, null, listOf(url))
            } else if (token != null) {
                request = request.withHeader("authorization", "Bearer " + token.token().reveal())
            }
        }
        val response: ZitadelHttpResponse =
            try {
                http.send(request, options.timeout ?: source.timeout)
            } catch (e: IOException) {
                throw ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, e)
            } catch (e: IllegalArgumentException) {
                throw ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, e)
            }
        var value: Any? = null
        if (response.status == 200) {
            if (response.body.size > ZitadelHttp.MAX_ANSWER) {
                throw ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE)
            }
            value =
                try {
                    Json.parse(response.text())
                } catch (e: IllegalArgumentException) {
                    throw ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, e)
                }
        }
        if (optional && response.status == 404) {
            return null
        }
        if (value !is Map<*, *>) {
            val moved = listOf(301, 302, 303, 307, 308).contains(response.status)
            throw ZitadelAuthException(
                if (response.status >= 500 || moved) ZitadelErrorCode.SERVER_UNAVAILABLE
                else ZitadelErrorCode.SERVER_REFUSED,
            )
        }
        return Json.map(value)
    }

    private companion object {
        fun endpoint(value: Any?): Boolean {
            if (value !is String || !Urls.isSecure(value)) {
                return false
            }
            val uri = Urls.parse(value) ?: return false
            return uri.rawUserInfo == null
        }

        fun answerOf(value: Any?): ZitadelAnswer {
            val decision =
                Json.map(value)["decision"] as? Boolean
                    ?: throw ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE)
            return ZitadelAnswer(decision, null)
        }

        /**
         * The white space of JavaScript's regular expression class, so that every language writes
         * the same ID.
         */
        fun isSpace(c: Int): Boolean =
            (c in 0x09..0x0d) ||
                c == 0x20 ||
                c == 0xa0 ||
                c == 0x1680 ||
                (c in 0x2000..0x200a) ||
                c == 0x2028 ||
                c == 0x2029 ||
                c == 0x202f ||
                c == 0x205f ||
                c == 0x3000 ||
                c == 0xfeff
    }
}
