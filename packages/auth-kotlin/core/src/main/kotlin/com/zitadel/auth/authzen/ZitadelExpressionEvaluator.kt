package com.zitadel.auth.authzen

/**
 * Reads one mapping expression of a tool. It returns the value, or a [Found] whose `present` is
 * false for a missing optional member. A value that is outside what the evaluator reads is refused
 * by throwing, and never returned as a default.
 */
fun interface ZitadelExpressionEvaluator {
    /** The result of one expression. [present] is false for a missing optional member. */
    data class Found(val present: Boolean, val value: Any?)

    /** Reads [expression] against the claims of [token] and the [params] of the call. */
    fun evaluate(expression: String, token: Map<String, Any?>, params: Any?): Found
}
