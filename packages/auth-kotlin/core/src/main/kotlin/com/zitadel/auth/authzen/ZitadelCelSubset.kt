package com.zitadel.auth.authzen

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.internal.Json

/**
 * The CEL subset that the mappings use: constants and member paths of `$token` and `$params`. Any
 * other expression is refused with a configuration error, so that a mapping that this reader does
 * not understand never passes as a question with an empty or default value. A plain text that does
 * not start with a dollar sign is a constant, and `$$` is a dollar sign followed by the rest.
 */
class ZitadelCelSubset : ZitadelExpressionEvaluator {
    /** Reads [expression] against the claims of [token] and the [params] of the call. */
    override fun evaluate(
        expression: String,
        token: Map<String, Any?>,
        params: Any?,
    ): ZitadelExpressionEvaluator.Found {
        if (!expression.startsWith("\$")) {
            return ZitadelExpressionEvaluator.Found(true, expression)
        }
        if (expression.startsWith("\$\$")) {
            return ZitadelExpressionEvaluator.Found(true, expression.substring(1))
        }
        val constant = expression.substring(1)
        when (constant) {
            "true" -> return ZitadelExpressionEvaluator.Found(true, true)
            "false" -> return ZitadelExpressionEvaluator.Found(true, false)
            "null" -> return ZitadelExpressionEvaluator.Found(true, null)
        }
        if (QUOTED.matchEntire(constant) != null) {
            return ZitadelExpressionEvaluator.Found(
                true,
                constant.substring(1, constant.length - 1),
            )
        }
        if (NUMBER.matchEntire(constant) != null) {
            val normalised = LEADING_ZEROS.replaceFirst(constant, "\$1")
            return ZitadelExpressionEvaluator.Found(true, Json.parse(normalised))
        }
        val path = PATH.matchEntire(expression) ?: throw ZitadelAuthException.config("expression")
        var value: Any? = if (path.groupValues[1] == "token") token else params
        for (step in path.groupValues[2].substring(1).split(".")) {
            val optional = step.startsWith("?")
            val name = if (optional) step.substring(1) else step
            val map = value as? Map<*, *>
            if (map == null || !map.containsKey(name)) {
                if (optional) {
                    return ZitadelExpressionEvaluator.Found(false, null)
                }
                throw ZitadelAuthException.config("expression")
            }
            value = map[name]
        }
        return ZitadelExpressionEvaluator.Found(true, value)
    }

    private companion object {
        val QUOTED = Regex("""'[^'\\]*+'|"[^"\\]*+"""")
        val NUMBER = Regex("""-?\d++(\.\d++)?([eE][+-]?\d++)?""")
        val LEADING_ZEROS = Regex("""^(-?)0+(?=\d)""")
        val PATH = Regex("""\$(token|params)((?:\.\??[A-Za-z_][A-Za-z0-9_]*+)++)""")
    }
}
