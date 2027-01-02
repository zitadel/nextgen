package com.zitadel.auth.grant

import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.internal.Params

/**
 * The authorization code grant, which trades the code of a login for tokens. The verifier is the
 * PKCE secret of the login and never prints. The redirect URL must be the one of the login.
 */
class ZitadelCodeGrant(
    val code: String,
    val verifier: String,
    val redirectUrl: String,
    val resources: List<ZitadelResourceUrl>,
) : ZitadelGrant {
    /** The form of the code exchange, with the code, the verifier and the redirect URL. */
    override fun parameters(): Params =
        ZitadelGrant.params(
            null,
            resources,
            "grant_type",
            "authorization_code",
            "code",
            code,
            "code_verifier",
            verifier,
            "redirect_uri",
            redirectUrl,
        )

    /** The name of the grant only, so that the code and the verifier never print. */
    override fun toString(): String = "ZitadelCodeGrant"
}
