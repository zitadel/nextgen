package com.zitadel.auth.credential

/**
 * An ID token that the server issued. It is a secret, so it never prints, and an empty value is
 * refused with a configuration error for the field `secret`.
 */
class ZitadelIdToken private constructor(value: String) : ZitadelSecret(value) {
    companion object {
        /** An ID token with the given text. An empty text is refused with a configuration error. */
        fun of(value: String): ZitadelIdToken = ZitadelIdToken(value)
    }
}
