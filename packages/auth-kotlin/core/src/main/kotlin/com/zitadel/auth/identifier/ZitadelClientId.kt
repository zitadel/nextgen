package com.zitadel.auth.identifier

import com.zitadel.auth.failure.ZitadelAuthException

/**
 * The client ID of the application at ZITADEL. It is never empty, and an empty value is a
 * configuration error for the field `clientId`.
 */
data class ZitadelClientId(val value: String) {
    init {
        if (value.isEmpty()) {
            throw ZitadelAuthException.config("clientId")
        }
    }

    override fun toString(): String = value

    companion object {
        /**
         * The identifier with the given value. An empty value is refused with a configuration
         * error.
         */
        fun of(value: String): ZitadelClientId = ZitadelClientId(value)
    }
}
