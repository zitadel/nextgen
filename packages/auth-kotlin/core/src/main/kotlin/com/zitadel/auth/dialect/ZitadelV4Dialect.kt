package com.zitadel.auth.dialect

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.identifier.ZitadelIdpId
import com.zitadel.auth.identifier.ZitadelProjectId
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.identifier.ZitadelTeamId
import com.zitadel.auth.internal.Json
import com.zitadel.auth.jose.ZitadelClaims

/**
 * ZITADEL v4. It is opt-in: Nextgen (v5) is the default dialect. A team is an organization, and
 * the roles of a project arrive in one claim that maps each role to the organizations that hold
 * it. The scopes ask for the organization, the identity provider and the audience of each
 * project.
 */
class ZitadelV4Dialect : ZitadelDialect {
    /**
     * The scopes of a v4 login: the resource owner, the project roles, then the organization, the
     * identity provider and the audience of each project when they are given.
     */
    override fun scopes(
        team: ZitadelTeamId?,
        idpHint: ZitadelIdpId?,
        projects: List<ZitadelProjectId>,
    ): List<ZitadelScope> {
        val out =
            mutableListOf(
                "urn:zitadel:iam:user:resourceowner",
                "urn:zitadel:iam:org:projects:roles",
            )
        if (team != null) {
            out.add("urn:zitadel:iam:org:id:$team")
        }
        if (idpHint != null) {
            out.add("urn:zitadel:iam:org:idp:id:$idpHint")
        }
        projects.forEach { out.add("urn:zitadel:iam:org:project:id:$it:aud") }
        return out.map { ZitadelScope.of(it) }
    }

    /**
     * The principal of a v4 token. The roles come from the project roles claim, and the team from
     * the resource owner claim. A role with an empty name, or a team with an empty id, is left out.
     */
    override fun principal(claims: ZitadelClaims, token: ZitadelAccessToken?): ZitadelPrincipal {
        val roles = LinkedHashMap<String, List<ZitadelTeamId>>()
        Json.map(claims.get("urn:zitadel:iam:org:project:roles")).forEach { (role, teams) ->
            if (role.isNotEmpty()) {
                roles[role] =
                    Json.map(teams).keys.filter { it.isNotEmpty() }.map { ZitadelTeamId.of(it) }
            }
        }
        return Principals.of(
            claims,
            token,
            claims.text("urn:zitadel:iam:user:resourceowner:id"),
            roles,
            true,
        )
    }
}
