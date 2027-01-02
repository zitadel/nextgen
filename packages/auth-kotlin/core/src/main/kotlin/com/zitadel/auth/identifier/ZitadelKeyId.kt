package com.zitadel.auth.identifier

import com.zitadel.auth.failure.ZitadelAuthException

/**
 * The ID of a key that signs a token or a proof. It is never empty, and an empty value is a
 * configuration error for the field `keyId`.
 */
data class ZitadelKeyId(val value: String) {
    init {
        if (value.isEmpty()) {
            throw ZitadelAuthException.config("keyId")
        }
    }

    override fun toString(): String = value

    companion object {
        /**
         * The identifier with the given value. An empty value is refused with a configuration
         * error.
         */
        fun of(value: String): ZitadelKeyId = ZitadelKeyId(value)
    }
}
