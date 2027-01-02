package com.zitadel.auth.resource

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.dialect.ZitadelExpectation
import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.dialect.ZitadelTokenVerifier
import com.zitadel.auth.jose.ZitadelJwt

/**
 * Chooses the verifier of a token by its form: a token that looks like a JWT is verified locally
 * with the keys of the issuer, and any other token is verified by introspection. The choice only
 * picks the verifier, so a token that is refused by the chosen verifier is refused, never tried
 * with the other one.
 */
data class ZitadelTokenFormVerifier(
    val local: ZitadelTokenVerifier,
    val remote: ZitadelTokenVerifier,
) : ZitadelTokenVerifier {
    /**
     * The principal of the token, as the verifier of its form gives it. A token that is not
     * accepted by that verifier throws the error of that verifier.
     */
    override fun verify(token: ZitadelAccessToken, want: ZitadelExpectation): ZitadelPrincipal =
        (if (ZitadelJwt.looksLike(token.reveal())) local else remote).verify(token, want)
}
