package com.zitadel.auth.credential

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.internal.Bytes

/**
 * A secret value, such as a client secret, a token or a cookie key. It is the base of the typed
 * secrets, so that a token is never mistaken for another one. It never prints: every string form is
 * redacted, and the text is read only through [reveal]. Two secrets are equal when they have the
 * same class and the same text, compared in constant time. An empty value is refused with a
 * configuration error for the field `secret`.
 */
open class ZitadelSecret protected constructor(private val value: String) {
    init {
        if (value.isEmpty()) {
            throw ZitadelAuthException.config("secret")
        }
    }

    /**
     * The secret text. The caller must not log it or keep it longer than the call that needs it.
     */
    fun reveal(): String = value

    /** The text `[redacted]`. The secret text never appears in any string form of the secret. */
    final override fun toString(): String = "[redacted]"

    /**
     * Whether the other value is a secret of the same class with the same text. The text is
     * compared in constant time. Any other value, including null, is not equal.
     */
    final override fun equals(other: Any?): Boolean {
        val secret = other as? ZitadelSecret ?: return false
        return secret.javaClass == javaClass && Bytes.constantTimeEquals(secret.value, value)
    }

    /** The hash code of the secret text. */
    final override fun hashCode(): Int = value.hashCode()

    companion object {
        /**
         * A secret with the given text. An empty text is refused with a configuration error for the
         * field `secret`.
         */
        fun of(value: String): ZitadelSecret = ZitadelSecret(value)
    }
}
