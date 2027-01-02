package com.zitadel.auth.identifier

import com.zitadel.auth.failure.ZitadelAuthException

/**
 * The ID of a user at ZITADEL. It is never empty, and an empty value is a configuration error for
 * the field `userId`.
 */
data class ZitadelUserId(val value: String) {
    init {
        if (value.isEmpty()) {
            throw ZitadelAuthException.config("userId")
        }
    }

    override fun toString(): String = value

    companion object {
        /**
         * The identifier with the given value. An empty value is refused with a configuration
         * error.
         */
        fun of(value: String): ZitadelUserId = ZitadelUserId(value)
    }
}
