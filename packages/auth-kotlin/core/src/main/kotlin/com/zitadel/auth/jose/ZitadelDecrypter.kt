package com.zitadel.auth.jose

/**
 * Opens an encrypted body, RFC 7516. A token that cannot be opened is refused with a token error of
 * this library, and the message never holds the token.
 */
interface ZitadelDecrypter {
    /**
     * The plaintext of the compact JWE. A token that is malformed, not authenticated or in an
     * unsupported form throws a [com.zitadel.auth.failure.ZitadelAuthException] with the code
     * `token_invalid`.
     */
    fun decrypt(token: String): String
}
