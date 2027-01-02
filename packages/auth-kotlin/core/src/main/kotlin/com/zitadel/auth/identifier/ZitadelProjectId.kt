package com.zitadel.auth.identifier

import com.zitadel.auth.failure.ZitadelAuthException

/**
 * The ID of the ZITADEL project that the application belongs to. It is never empty, and an empty
 * value is a configuration error for the field `projectId`.
 */
data class ZitadelProjectId(val value: String) {
    init {
        if (value.isEmpty()) {
            throw ZitadelAuthException.config("projectId")
        }
    }

    override fun toString(): String = value

    companion object {
        /**
         * The identifier with the given value. An empty value is refused with a configuration
         * error.
         */
        fun of(value: String): ZitadelProjectId = ZitadelProjectId(value)
    }
}
