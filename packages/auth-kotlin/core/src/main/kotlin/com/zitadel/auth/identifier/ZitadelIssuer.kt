package com.zitadel.auth.identifier

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.internal.Urls

/**
 * The address of the ZITADEL instance that issues the tokens. It must be HTTPS or a loopback
 * address, carry no user information, no query, no fragment and no surrounding spaces. A value that
 * breaks one of these rules is refused with a configuration error for the field `issuer`, and the
 * value never reaches the message.
 */
data class ZitadelIssuer(val value: String) {
    init {
        if (
            !Urls.isSecure(value) ||
                Urls.parse(value)?.rawUserInfo != null ||
                value != value.trim() ||
                value.contains("#") ||
                value.contains("?")
        ) {
            throw ZitadelAuthException.config("issuer")
        }
    }

    override fun toString(): String = value

    companion object {
        /** The issuer with the given address. A value that is not a valid issuer is refused. */
        fun of(value: String): ZitadelIssuer = ZitadelIssuer(value)
    }
}
