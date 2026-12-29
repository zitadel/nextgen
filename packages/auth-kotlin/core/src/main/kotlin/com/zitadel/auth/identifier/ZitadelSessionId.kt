package com.zitadel.auth.identifier

import com.zitadel.auth.failure.ZitadelAuthException

/**
 * The ID of a ZITADEL session. It is never empty, and an empty value is a configuration error for
 * the field `sessionId`.
 */
data class ZitadelSessionId(val value: String) {
    init {
        if (value.isEmpty()) {
            throw ZitadelAuthException.config("sessionId")
        }
    }

    override fun toString(): String = value

    companion object {
        /**
         * The identifier with the given value. An empty value is refused with a configuration
         * error.
         */
        fun of(value: String): ZitadelSessionId = ZitadelSessionId(value)
    }
}
