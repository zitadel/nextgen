package com.zitadel.auth.permission

/**
 * Answers the permission questions of the kinds it names. The application adds its own deciders for
 * the actions it defines, and a decider must return exactly one answer for each question it is
 * given, in the same order.
 */
interface ZitadelDecider {
    /** The kinds of subject that this decider answers. The default answers only `action`. */
    fun answers(): Set<String> = setOf("action")

    /**
     * One answer for each question, in the same order as the questions. A list of another size is
     * refused by the caller with a server refusal error.
     */
    fun decide(questions: List<ZitadelQuestion>): List<ZitadelAnswer>
}
