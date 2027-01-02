package com.zitadel.auth.identifier

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.internal.Urls

/**
 * The address of a protected resource, the audience of a token that the library checks. It must be
 * HTTPS or a loopback address, carry no user information, no query, no fragment and no surrounding
 * spaces. The default port of the scheme is dropped, so that two spellings of one address compare
 * equal. A value that breaks a rule is refused with a configuration error for the field
 * `resourceUrl`, and the value never reaches the message.
 */
data class ZitadelResourceUrl private constructor(val value: String) {

    override fun toString(): String = value

    companion object {
        /**
         * The resource URL with the given address, with the default port dropped. A value that is
         * not valid is refused with a configuration error.
         */
        fun of(value: String): ZitadelResourceUrl {
            if (
                !Urls.isSecure(value) ||
                    Urls.parse(value)?.rawUserInfo != null ||
                    value != value.trim() ||
                    value.contains("#") ||
                    value.contains("?")
            ) {
                throw ZitadelAuthException.config("resourceUrl")
            }
            return ZitadelResourceUrl(dropDefaultPort(value))
        }

        private fun dropDefaultPort(value: String): String =
            value
                .replaceFirst(Regex("(?i)^(https://[^/?#]*):443(?=[/?#]|\$)"), "\$1")
                .replaceFirst(Regex("(?i)^(http://[^/?#]*):80(?=[/?#]|\$)"), "\$1")
    }
}
