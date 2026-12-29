package com.zitadel.auth.permission

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.identifier.ZitadelRole

/**
 * Answers the questions about roles by asking the principal whether it holds the role in the team.
 * A role needs a team, so a principal without a team holds no role. A question whose subject is not
 * a role is a configuration error for the field `decider`.
 */
class ZitadelRoleDecider : ZitadelDecider {
    /** The kind `role`. */
    override fun answers(): Set<String> = setOf("role")

    /**
     * One answer for each question. A role that the principal holds in the team is allowed, and any
     * other role is denied with the reason `role missing`.
     */
    override fun decide(questions: List<ZitadelQuestion>): List<ZitadelAnswer> =
        questions.map { question ->
            val role =
                question.subject as? ZitadelRole ?: throw ZitadelAuthException.config("decider")
            val team = question.team ?: question.principal.team
            if (question.principal.holds(role, team)) {
                ZitadelAnswer.allow()
            } else {
                ZitadelAnswer.deny("role missing")
            }
        }
}
