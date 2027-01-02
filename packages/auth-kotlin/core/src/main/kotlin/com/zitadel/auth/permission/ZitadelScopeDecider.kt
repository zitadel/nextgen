package com.zitadel.auth.permission

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.identifier.ZitadelScope

/**
 * Answers the questions about scopes by asking the principal whether its token carries the scope.
 * The team of a question does not change the answer. A question whose subject is not a scope is a
 * configuration error for the field `decider`.
 */
class ZitadelScopeDecider : ZitadelDecider {
    /** The kind `scope`. */
    override fun answers(): Set<String> = setOf("scope")

    /**
     * One answer for each question. A scope that the principal has is allowed, and any other scope
     * is denied with the reason `scope missing`.
     */
    override fun decide(questions: List<ZitadelQuestion>): List<ZitadelAnswer> =
        questions.map { question ->
            val scope =
                question.subject as? ZitadelScope ?: throw ZitadelAuthException.config("decider")
            if (question.principal.hasScope(scope)) {
                ZitadelAnswer.allow()
            } else {
                ZitadelAnswer.deny("scope missing")
            }
        }
}
