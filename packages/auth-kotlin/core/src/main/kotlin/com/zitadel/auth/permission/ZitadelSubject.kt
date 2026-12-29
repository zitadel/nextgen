package com.zitadel.auth.permission

/**
 * What a permission question is about: a role, a scope or an action. The [kind] names the decider
 * that answers the question, and the [value] is the name of the subject as the application writes
 * it.
 */
interface ZitadelSubject {
    /**
     * The kind of the subject, such as `role`, `scope` or `action`. A decider answers only the
     * kinds it names.
     */
    fun kind(): String

    /** The name of the subject. It is never empty. */
    val value: String
}
