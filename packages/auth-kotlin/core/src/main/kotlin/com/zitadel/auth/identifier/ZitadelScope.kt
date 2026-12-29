package com.zitadel.auth.identifier

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.permission.ZitadelSubject

/**
 * The name of an OAuth scope. It is a subject of a permission question. It is never empty and holds
 * no whitespace, not even the non-breaking space, because a scope list is written as a
 * space-separated string. A value that breaks a rule is refused with a configuration error for the
 * field `scope`.
 */
data class ZitadelScope(override val value: String) : ZitadelSubject {
    init {
        if (value.isEmpty() || value.any { Character.isWhitespace(it.code) || it.code == 0xa0 }) {
            throw ZitadelAuthException.config("scope")
        }
    }

    override fun kind(): String = "scope"

    override fun toString(): String = value

    companion object {
        /** The scope with the given name. A name that is empty or holds whitespace is refused. */
        fun of(value: String): ZitadelScope = ZitadelScope(value)
    }
}
