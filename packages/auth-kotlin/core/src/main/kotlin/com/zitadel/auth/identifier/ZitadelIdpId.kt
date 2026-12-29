package com.zitadel.auth.identifier

import com.zitadel.auth.failure.ZitadelAuthException

/**
 * The ID of an identity provider configured at ZITADEL. It is never empty, and an empty value is a
 * configuration error for the field `idpId`.
 */
data class ZitadelIdpId(val value: String) {
    init {
        if (value.isEmpty()) {
            throw ZitadelAuthException.config("idpId")
        }
    }

    override fun toString(): String = value

    companion object {
        /**
         * The identifier with the given value. An empty value is refused with a configuration
         * error.
         */
        fun of(value: String): ZitadelIdpId = ZitadelIdpId(value)
    }
}
