package com.zitadel.auth.credential

/**
 * A refresh token that the server issued. It is a secret, so it never prints, and an empty value is
 * refused with a configuration error for the field `secret`.
 */
class ZitadelRefreshToken private constructor(value: String) : ZitadelSecret(value) {
    companion object {
        /**
         * A refresh token with the given text. An empty text is refused with a configuration error.
         */
        fun of(value: String): ZitadelRefreshToken = ZitadelRefreshToken(value)
    }
}
