package com.zitadel.auth.dialect

import com.zitadel.auth.credential.ZitadelAccessToken

/**
 * Checks an access token against what the application expects and turns the token into a principal.
 * It is the one place where a token becomes a caller, so a caller that is not checked never reaches
 * the application. A token that does not match the expectation throws a
 * [com.zitadel.auth.failure.ZitadelAuthException].
 */
fun interface ZitadelTokenVerifier {
    /**
     * The principal of a token that matches the expectation. It throws when the token is invalid,
     * expired, or names another issuer or audience.
     */
    fun verify(token: ZitadelAccessToken, want: ZitadelExpectation): ZitadelPrincipal
}
