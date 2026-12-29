package com.zitadel.auth.identifier

import com.zitadel.auth.failure.ZitadelAuthException

/**
 * The audience of a token: the identifier of the API that the token is for. It is never empty, and
 * an empty value is a configuration error for the field `audience`.
 */
data class ZitadelAudience(val value: String) {
    init {
        if (value.isEmpty()) {
            throw ZitadelAuthException.config("audience")
        }
    }

    override fun toString(): String = value

    companion object {
        /**
         * The identifier with the given value. An empty value is refused with a configuration
         * error.
         */
        fun of(value: String): ZitadelAudience = ZitadelAudience(value)
    }
}
