package com.zitadel.auth.jose

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json

/**
 * The fingerprint of a public key, RFC 7638. It is the SHA-256 digest of the required members of
 * the key in their lexical order, so that one key has one fingerprint in every language. A key type
 * that the library does not know is refused with a configuration error for the field `key`.
 */
object ZitadelThumbprint {
    /**
     * The base64url text of the thumbprint of the key. A key whose type is not RSA, EC or OKP
     * throws a configuration error.
     */
    fun of(key: ZitadelPublicKey): String {
        val names =
            when (key.jwk["kty"]) {
                "RSA" -> listOf("e", "kty", "n")
                "EC" -> listOf("crv", "kty", "x", "y")
                "OKP" -> listOf("crv", "kty", "x")
                else -> throw ZitadelAuthException.config("key")
            }
        val ordered = LinkedHashMap<String, Any?>()
        for (name in names) {
            if (key.jwk.containsKey(name)) {
                ordered[name] = key.jwk[name]
            }
        }
        return Bytes.sha256Url(Json.write(ordered))
    }

    /** True if the JWK has a form that the library reads, without a private member. */
    fun usable(jwk: Map<String, Any?>): Boolean = Keys.usable(jwk)
}
