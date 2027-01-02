package com.zitadel.auth.dialect

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.identifier.ZitadelClientId
import com.zitadel.auth.identifier.ZitadelRole
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.identifier.ZitadelTeamId
import com.zitadel.auth.identifier.ZitadelUserId
import com.zitadel.auth.jose.ZitadelClaims
import java.time.Instant

/**
 * The checked caller of a request: a person or a service, its id, its active team, the roles that
 * it holds in each team, its scopes and the facts of its login. The team, the client, the login
 * context, the time of the login and the actor are null when the token does not carry them, and the
 * lists are empty. The access token is kept only so that the application can call another part of
 * the same API, and [toString] never prints it.
 */
class ZitadelPrincipal(
    val kind: ZitadelPrincipalKind,
    val id: ZitadelUserId,
    val team: ZitadelTeamId?,
    val clientId: ZitadelClientId?,
    roles: Map<String, List<ZitadelTeamId>>?,
    scopes: List<ZitadelScope>?,
    val acr: String?,
    amr: List<String>?,
    val authTime: Instant?,
    val actor: ZitadelUserId?,
    claims: ZitadelClaims?,
    val token: ZitadelAccessToken?,
) {
    private val roleTeams: Map<String, List<ZitadelTeamId>> = roles?.toSortedMap() ?: emptyMap()

    /** The scopes that the token grants, in the order of the token. */
    val scopes: List<ZitadelScope> = scopes?.toList() ?: emptyList()

    /** The authentication methods that the login used, such as `pwd`, or an empty list. */
    val amr: List<String> = amr?.toList() ?: emptyList()

    /**
     * The claims of the token that the principal was read from. They may hold personal data, so
     * they are not printed.
     */
    val claims: ZitadelClaims = claims ?: ZitadelClaims(emptyMap())

    /**
     * Every role of the caller, in the order of the role names, across all teams. A role that the
     * caller holds in several teams is listed once.
     */
    fun roles(): List<ZitadelRole> = roles(null)

    /**
     * The roles that the caller holds in the team, in the order of the role names. A null team
     * gives every role, as [roles] does.
     */
    fun roles(team: ZitadelTeamId?): List<ZitadelRole> =
        roleTeams
            .filter { (_, teams) -> team == null || teams.contains(team) }
            .keys
            .map { ZitadelRole.of(it) }

    /** Whether the caller holds the role in any team. */
    fun hasRole(role: ZitadelRole): Boolean = roles().contains(role)

    /**
     * Whether the caller holds the role in the team. This is the check that an authorization
     * decision uses: a role held in another team, or a null team, does not count.
     */
    fun holds(role: ZitadelRole, team: ZitadelTeamId?): Boolean {
        val teams = roleTeams[role.value]
        return teams != null && team != null && teams.contains(team)
    }

    /**
     * A copy of the principal with the active team replaced by the team given. The copy keeps the
     * roles, the token and every other fact, and the original is not changed.
     */
    fun withTeam(next: ZitadelTeamId): ZitadelPrincipal =
        ZitadelPrincipal(
            kind,
            id,
            next,
            clientId,
            roleTeams,
            scopes,
            acr,
            amr,
            authTime,
            actor,
            claims,
            token,
        )

    /** Whether the token grants the scope. */
    fun hasScope(scope: ZitadelScope): Boolean = scopes.contains(scope)

    /**
     * The kind and the id of the caller. The token and the claims are never printed, because they
     * may hold a secret or personal data.
     */
    override fun toString(): String = "ZitadelPrincipal[${kind.wire()} $id]"
}
