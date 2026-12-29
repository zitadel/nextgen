package com.zitadel.auth.credential

/**
 * An access token that the server issued. It is a secret, so it never prints, and an empty value is
 * refused with a configuration error for the field `secret`.
 */
class ZitadelAccessToken private constructor(value: String) : ZitadelSecret(value) {
    companion object {
        /**
         * An access token with the given text. An empty text is refused with a configuration error.
         */
        fun of(value: String): ZitadelAccessToken = ZitadelAccessToken(value)
    }
}
