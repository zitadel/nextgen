package com.zitadel.auth.authzen

import com.zitadel.auth.permission.ZitadelAnswer

/**
 * Answers a list of AuthZEN questions, one answer for each question in the same order. It is how a
 * COAZ mapping of an MCP tool asks the decision point. An answer list of another size is refused by
 * the caller.
 */
fun interface ZitadelCoazEvaluator {
    /** The answers to the questions, in the order of the questions. */
    fun evaluate(questions: List<ZitadelEvaluation>): List<ZitadelAnswer>
}
