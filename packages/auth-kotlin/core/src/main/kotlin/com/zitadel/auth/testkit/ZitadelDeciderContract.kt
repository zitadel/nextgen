package com.zitadel.auth.testkit

import com.zitadel.auth.permission.ZitadelDecider
import com.zitadel.auth.permission.ZitadelQuestion
import com.zitadel.auth.testkit.Checks.check

/**
 * The contract of a decider: it gives one answer for each question, in order, and it answers
 * nothing when there are no questions. A decider that drops or adds answers fails with an
 * [AssertionError].
 */
object ZitadelDeciderContract {
    /**
     * Checks an empty list of questions, then the given questions, and that the decider names at
     * least one kind of answer it gives.
     */
    fun verify(decider: ZitadelDecider, questions: List<ZitadelQuestion>) {
        check(decider.decide(emptyList()).isEmpty(), "answers without questions")
        check(decider.decide(questions).size == questions.size, "not one answer for each question")
        check(decider.answers().isNotEmpty(), "it answers nothing")
    }
}
