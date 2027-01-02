package com.zitadel.auth.dialect

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.identifier.ZitadelIdpId
import com.zitadel.auth.identifier.ZitadelProjectId
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.identifier.ZitadelTeamId
import com.zitadel.auth.jose.ZitadelClaims

/**
 * The next generation of ZITADEL. The scopes name the team and the identity provider, and the team
 * is the one team of the token, so the roles of the token all belong to it. The projects do not add
 * a scope in this version.
 */
class ZitadelV5Dialect : ZitadelDialect {
    /**
     * The scopes of a v5 login: the team and the identity provider when they are given. The
     * projects add nothing.
     */
    override fun scopes(
        team: ZitadelTeamId?,
        idpHint: ZitadelIdpId?,
        projects: List<ZitadelProjectId>,
    ): List<ZitadelScope> {
        val out = mutableListOf<ZitadelScope>()
        if (team != null) {
            out.add(ZitadelScope.of("team:$team"))
        }
        if (idpHint != null) {
            out.add(ZitadelScope.of("idp:$idpHint"))
        }
        return out
    }

    /**
     * The principal of a v5 token. The team is the team_id claim, and every role in the roles claim
     * is held in that team. A token without a team holds its roles in no team. A token whose client
     * is in its audience, or that names a delegation, is a person's unless the client is the
     * machine itself, so a person without a login claim is still a person.
     */
    override fun principal(claims: ZitadelClaims, token: ZitadelAccessToken?): ZitadelPrincipal {
        val team = claims.text("team_id")
        val teams = if (team == null) emptyList<ZitadelTeamId>() else listOf(ZitadelTeamId.of(team))
        val roles = LinkedHashMap<String, List<ZitadelTeamId>>()
        claims.texts("roles").forEach { roles[it] = teams }
        return Principals.of(
            claims,
            token,
            team,
            roles,
            audienceShowsLogin = true,
            delegationShowsLogin = true,
        )
    }
}
