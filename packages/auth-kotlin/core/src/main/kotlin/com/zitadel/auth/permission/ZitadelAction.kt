package com.zitadel.auth.permission

import com.zitadel.auth.failure.ZitadelAuthException

/**
 * An action on an object, such as `edit`. The application decides it with its own decider, because
 * only the application knows what the action means. An empty name is refused with a configuration
 * error for the field `action`.
 */
data class ZitadelAction(override val value: String) : ZitadelSubject {
    init {
        if (value.isEmpty()) {
            throw ZitadelAuthException.config("action")
        }
    }

    /** The kind `action`, which the application's decider answers. */
    override fun kind(): String = "action"

    companion object {
        /** The action with the given name. An empty name is refused with a configuration error. */
        fun of(value: String): ZitadelAction = ZitadelAction(value)
    }
}
