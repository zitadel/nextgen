package com.zitadel.auth.identifier

import com.zitadel.auth.failure.ZitadelAuthException

/**
 * The ID of a team, which is an organization inside a ZITADEL instance. It is never empty, and an
 * empty value is a configuration error for the field `teamId`.
 */
data class ZitadelTeamId(val value: String) {
    init {
        if (value.isEmpty()) {
            throw ZitadelAuthException.config("teamId")
        }
    }

    override fun toString(): String = value

    companion object {
        /**
         * The identifier with the given value. An empty value is refused with a configuration
         * error.
         */
        fun of(value: String): ZitadelTeamId = ZitadelTeamId(value)
    }
}
