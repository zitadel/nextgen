package com.zitadel.auth.policy

import com.zitadel.auth.authzen.ZitadelEntity
import com.zitadel.auth.authzen.ZitadelEvaluation
import com.zitadel.auth.authzen.ZitadelExpressionEvaluator
import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.internal.Json
import java.math.BigDecimal
import java.math.BigInteger

/**
 * The COAZ mapping of MCP calls to AuthZEN questions. A mapping is checked before it is used: a
 * text that is not a constant, a `$token` or `$params` path, or a `$$` escape is refused, and so is
 * a member that the mapping does not know. An ID that comes from a number is written with every
 * digit, and a number that a double cannot hold exactly is refused rather than rounded.
 */
internal object Coaz {
    private val EXPRESSION =
        Regex(
            """(?s)\$\$.*+|\$(token|params)((\.\??[A-Za-z_][A-Za-z0-9_]*+)++)|[^$].*+|""",
        )

    private val SAFE: BigInteger = BigInteger.valueOf((1L shl 53) - 1)

    private val MEMBERS: Set<String> = setOf("subject", "action", "resource", "context")

    /** The error of a mapping that is not valid. */
    fun invalid(): ZitadelAuthException = ZitadelAuthException.config("coaz")

    /** The value as an object, or an empty map when the value is not an object. */
    fun objectOf(value: Any?): Map<String, Any?> = Json.map(value)

    /**
     * True for a method that asks for a decision, which is every method but the ones that need
     * none.
     */
    fun needsDecision(method: Any?): Boolean =
        method is String &&
            method !in listOf("initialize", "ping", "server/discover") &&
            !method.startsWith("notifications/")

    private fun checkValues(value: Any?) {
        when (value) {
            is String -> if (EXPRESSION.matchEntire(value) == null) throw invalid()
            is Map<*, *> -> value.values.forEach { checkValues(it) }
            is List<*> -> value.forEach { checkValues(it) }
        }
    }

    /** Checks one question, its members and its expressions. */
    fun check(evaluation: Map<String, Any?>) {
        val resource = objectOf(evaluation["resource"])
        val subject = evaluation["subject"]
        if (
            objectOf(evaluation["action"])["name"] !is String ||
                resource["type"] !is String ||
                resource["id"] !is String ||
                !MEMBERS.containsAll(evaluation.keys) ||
                (subject != null && objectOf(subject)["id"] != "\$token.sub")
        ) {
            throw invalid()
        }
        checkValues(evaluation)
    }

    /** The questions of a mapping, with the shared members merged into each one. */
    fun questions(mapping: Any?): List<Map<String, Any?>> {
        val top = objectOf(mapping)
        val shared = LinkedHashMap(top)
        val one = shared.remove("evaluation")
        val many = shared.remove("evaluations")
        val list = ArrayList<Map<String, Any?>>()
        if (one != null && top.size == 1) {
            list.add(objectOf(one))
        } else if (
            one == null &&
                many is List<*> &&
                many.isNotEmpty() &&
                many.none { objectOf(it).containsKey("subject") }
        ) {
            for (item in many) {
                val merged = LinkedHashMap<String, Any?>(shared)
                merged.putAll(objectOf(item))
                list.add(merged)
            }
        } else {
            throw invalid()
        }
        list.forEach { check(it) }
        return list
    }

    /**
     * The text of a whole number, exact to the digit, up to 2^53-1 in size. Any other number is
     * refused, because a number that a double rounds would name a different resource.
     */
    private fun wholeText(value: Any?): String? =
        when (value) {
            is Long ->
                if (value >= -((1L shl 53) - 1) && value <= (1L shl 53) - 1) value.toString()
                else null
            is Int -> value.toString()
            is BigInteger -> if (value.abs() <= SAFE) value.toString() else null
            is BigDecimal -> wholeDecimal(value)
            is Double ->
                if (value == Math.rint(value) && Math.abs(value) <= (1L shl 53) - 1) {
                    BigDecimal.valueOf(value).toBigInteger().toString()
                } else {
                    null
                }
            else -> null
        }

    private fun wholeDecimal(value: BigDecimal): String? {
        val stripped = value.stripTrailingZeros()
        if (stripped.scale() > 0) {
            return null
        }
        val whole = stripped.toBigInteger()
        return if (whole.abs() <= SAFE) whole.toString() else null
    }

    private fun text(
        expression: String,
        token: Map<String, Any?>,
        params: Any?,
        evaluator: ZitadelExpressionEvaluator,
    ): String {
        val found = evaluator.evaluate(expression, token, params)
        val value = found.value
        val text: String? =
            when (value) {
                is String -> if (value.isEmpty()) null else value
                is Number -> wholeText(value)
                else -> null
            }
        if (!found.present || text == null) {
            throw invalid()
        }
        return text
    }

    private fun fillValue(
        value: Any?,
        token: Map<String, Any?>,
        params: Any?,
        evaluator: ZitadelExpressionEvaluator,
    ): ZitadelExpressionEvaluator.Found =
        when (value) {
            is String ->
                if (value.startsWith("\$")) {
                    evaluator.evaluate(value, token, params)
                } else {
                    ZitadelExpressionEvaluator.Found(true, value)
                }
            is Map<*, *> -> {
                val out = LinkedHashMap<String, Any?>()
                value.forEach { (k, v) ->
                    val found = fillValue(v, token, params, evaluator)
                    if (found.present) {
                        out[k.toString()] = found.value
                    }
                }
                ZitadelExpressionEvaluator.Found(true, out)
            }
            is List<*> ->
                ZitadelExpressionEvaluator.Found(
                    true,
                    value
                        .map { fillValue(it, token, params, evaluator) }
                        .filter { it.present }
                        .map { it.value },
                )
            else -> ZitadelExpressionEvaluator.Found(true, value)
        }

    /** Fills one question with the claims of the caller and the params of the call. */
    fun fill(
        evaluation: Map<String, Any?>,
        token: Map<String, Any?>,
        params: Any?,
        evaluator: ZitadelExpressionEvaluator,
    ): ZitadelEvaluation {
        check(evaluation)
        val resource = objectOf(evaluation["resource"])
        val type = objectOf(evaluation["subject"])["type"]
        val context =
            fillValue(
                    evaluation.getOrDefault("context", emptyMap<String, Any?>()),
                    token,
                    params,
                    evaluator,
                )
                .value
        val actionName = objectOf(evaluation["action"])["name"] as? String ?: throw invalid()
        val resourceType = resource["type"] as? String ?: throw invalid()
        val resourceId = resource["id"] as? String ?: throw invalid()
        return ZitadelEvaluation(
            ZitadelEntity(
                type?.toString() ?: "identity",
                text("\$token.sub", token, params, evaluator),
            ),
            text(actionName, token, params, evaluator),
            ZitadelEntity(
                text(resourceType, token, params, evaluator),
                text(resourceId, token, params, evaluator),
            ),
            objectOf(context),
        )
    }

    /**
     * The questions of a message, or null for a method that nothing maps. A mapping that is given
     * is used as it is, and otherwise the method names the question with the caller and the server.
     */
    fun of(
        principal: ZitadelPrincipal,
        message: Map<String, Any?>,
        mappings: List<Any?>,
        audiences: List<String>,
        evaluator: ZitadelExpressionEvaluator,
    ): List<ZitadelEvaluation>? {
        val params = objectOf(message["params"])
        val claims = principal.claims.values
        if (mappings.isNotEmpty()) {
            return mappings.flatMap { questions(it) }.map { fill(it, claims, params, evaluator) }
        }
        val aud = claims["aud"]
        val server: String =
            when {
                aud is String -> aud
                else ->
                    audiences.firstOrNull { a -> aud is List<*> && aud.any { it == a } }
                        ?: audiences[0]
            }
        val method = message["method"].toString()
        val ref = objectOf(params["ref"])
        return when (method) {
            "tools/list",
            "resources/list",
            "resources/templates/list",
            "prompts/list",
            "tasks/list" -> one(principal, method, "mcp_server", server, emptyMap())
            "logging/setLevel" ->
                one(principal, method, "mcp_server", server, Json.of("level", params["level"]))
            "tools/call" -> one(principal, method, "tool", params["name"], emptyMap())
            "prompts/get" -> one(principal, method, "prompt", params["name"], emptyMap())
            "resources/read",
            "resources/subscribe",
            "resources/unsubscribe" -> one(principal, method, "resource", params["uri"], emptyMap())
            "completion/complete" ->
                if (ref["type"] == "ref/prompt") {
                    one(principal, method, "prompt", ref["name"], emptyMap())
                } else {
                    one(principal, method, "resource", ref["uri"], emptyMap())
                }
            "tasks/get",
            "tasks/result",
            "tasks/cancel" -> one(principal, method, "task", params["taskId"], emptyMap())
            "subscriptions/listen" ->
                one(
                    principal,
                    method,
                    "mcp_server",
                    server,
                    Json.of("notifications", params["notifications"]),
                )
            else -> null
        }
    }

    private fun one(
        principal: ZitadelPrincipal,
        action: String,
        type: String,
        id: Any?,
        extra: Map<String, Any?>,
    ): List<ZitadelEvaluation> {
        val context = LinkedHashMap<String, Any?>()
        val client = principal.clientId
        if (client != null) {
            context["agent"] = client.value
        }
        context.putAll(extra)
        return listOf(
            ZitadelEvaluation(
                ZitadelEntity("identity", principal.id.value),
                action,
                ZitadelEntity(type, if (id == null) "" else id.toString()),
                context,
            ),
        )
    }
}
