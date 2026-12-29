package com.zitadel.auth.identifier

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.permission.ZitadelSubject

/**
 * The name of a role that a user holds in a project. It is a subject of a permission question, and
 * it is never empty. An empty value is a configuration error for the field `role`.
 */
data class ZitadelRole(override val value: String) : ZitadelSubject {
    init {
        if (value.isEmpty()) {
            throw ZitadelAuthException.config("role")
        }
    }

    override fun kind(): String = "role"

    override fun toString(): String = value

    companion object {
        /** The role with the given name. An empty name is refused with a configuration error. */
        fun of(value: String): ZitadelRole = ZitadelRole(value)
    }
}
