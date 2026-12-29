package com.zitadel.auth.grant

import com.zitadel.auth.credential.ZitadelRefreshToken
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.internal.Params

/**
 * The refresh token grant, which trades a refresh token for new tokens. A missing refresh token
 * needs a new login, so it throws a login-required failure with no login address.
 */
class ZitadelRefreshGrant(
    val token: ZitadelRefreshToken?,
    val scopes: List<ZitadelScope> = emptyList(),
    val resources: List<ZitadelResourceUrl> = emptyList(),
) : ZitadelGrant {
    /** The form of the refresh with the token, the scopes and the resources. */
    override fun parameters(): Params {
        val refresh = token ?: throw ZitadelAuthException.loginRequired(null, null)
        return ZitadelGrant.params(
            scopes,
            resources,
            "grant_type",
            "refresh_token",
            "refresh_token",
            refresh.reveal(),
        )
    }
}
