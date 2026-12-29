package com.zitadel.auth.identifier

import com.zitadel.auth.failure.ZitadelAuthException

/**
 * The ID of a session that the server keeps for the application. It is never empty, and an empty
 * value is a configuration error for the field `serverSessionId`.
 */
data class ZitadelServerSessionId(val value: String) {
    init {
        if (value.isEmpty()) {
            throw ZitadelAuthException.config("serverSessionId")
        }
    }

    override fun toString(): String = value

    companion object {
        /**
         * The identifier with the given value. An empty value is refused with a configuration
         * error.
         */
        fun of(value: String): ZitadelServerSessionId = ZitadelServerSessionId(value)
    }
}
