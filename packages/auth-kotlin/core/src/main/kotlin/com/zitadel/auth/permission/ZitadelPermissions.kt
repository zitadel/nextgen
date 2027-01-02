package com.zitadel.auth.permission

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import java.util.IdentityHashMap

/**
 * Sends each question to the first decider that answers its kind, and gathers the answers in the
 * order of the questions. The default deciders answer roles and scopes, and the application adds
 * deciders for its own actions. A question that no decider answers, or an object on a question
 * whose kind is not `action`, is a configuration error for the field `decider`. A decider that
 * returns a different number of answers is a server refusal, so an answer is never lost.
 */
class ZitadelPermissions(
    deciders: List<ZitadelDecider> = listOf(ZitadelRoleDecider(), ZitadelScopeDecider()),
) : ZitadelDecider {
    private val deciders: List<ZitadelDecider> = deciders.toList()

    /** Whether a decider answers the kind. It is false when no decider does. */
    fun canAnswer(kind: String): Boolean = find(kind) != null

    /**
     * False if the decider of this kind ignores the team of a question. A kind that no decider
     * answers reads the team.
     */
    fun readsTeam(kind: String): Boolean = find(kind) !is ZitadelScopeDecider

    /**
     * The kinds that the default deciders answer, with `action` for the application's own deciders.
     */
    override fun answers(): Set<String> = setOf("role", "scope", "action")

    /**
     * One answer for each question, in the same order. A question whose decider cannot be found is
     * refused with a configuration error, and an answer that is null or has no reason and is not
     * allowed is denied with `no answer`.
     */
    override fun decide(questions: List<ZitadelQuestion>): List<ZitadelAnswer> {
        val groups = IdentityHashMap<ZitadelDecider, MutableList<Int>>()
        for (index in questions.indices) {
            val question = questions[index]
            val kind = question.subject.kind()
            val decider = find(kind)
            if (decider == null || (question.`object` != null && kind != "action")) {
                throw ZitadelAuthException.config("decider")
            }
            groups.getOrPut(decider) { mutableListOf() }.add(index)
        }
        val answers = MutableList(questions.size) { ZitadelAnswer.deny("no answer") }
        groups.forEach { (decider, indexes) ->
            val found: List<ZitadelAnswer?> = decider.decide(indexes.map { questions[it] })
            if (found.size != indexes.size) {
                throw ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED)
            }
            for (at in indexes.indices) {
                val answer = found[at]
                if (answer != null) {
                    answers[indexes[at]] =
                        if (answer.allowed || answer.reason != null) answer
                        else ZitadelAnswer.deny("no answer")
                }
            }
        }
        return answers
    }

    private fun find(kind: String): ZitadelDecider? = deciders.firstOrNull {
        it.answers().contains(kind)
    }
}
