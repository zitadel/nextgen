package com.zitadel.auth.dialect

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.identifier.ZitadelIdpId
import com.zitadel.auth.identifier.ZitadelProjectId
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.identifier.ZitadelTeamId
import com.zitadel.auth.jose.ZitadelClaims

/**
 * How one version of ZITADEL names teams, roles and scopes. A dialect builds the scopes that a
 * login asks for, and it reads the claims of a verified token into a [ZitadelPrincipal]. The
 * library picks the dialect from the configured version, so that one application can talk to a
 * server of either version without a change in its code.
 */
interface ZitadelDialect {
    /**
     * The scopes that a login asks for. The team and the identity-provider hint may be null, and a
     * null one adds no scope. The projects add their audience scope in the order given, and the
     * result is never empty for a version that has a default scope.
     */
    fun scopes(
        team: ZitadelTeamId?,
        idpHint: ZitadelIdpId?,
        projects: List<ZitadelProjectId>,
    ): List<ZitadelScope>

    /**
     * The principal of the claims of a token, with the access token kept for a later call. The
     * token may be null when the claims come from an introspection and no access token is at hand.
     * A claim that names no subject is refused with `token_invalid`.
     */
    fun principal(claims: ZitadelClaims, token: ZitadelAccessToken?): ZitadelPrincipal

    /**
     * The principal of the claims of a token that has no access token at hand. It is the same as
     * [principal] with a null token.
     */
    fun principal(claims: ZitadelClaims): ZitadelPrincipal = principal(claims, null)
}
