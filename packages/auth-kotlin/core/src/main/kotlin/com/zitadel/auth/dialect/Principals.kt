package com.zitadel.auth.dialect

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.identifier.ZitadelClientId
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.identifier.ZitadelTeamId
import com.zitadel.auth.identifier.ZitadelUserId
import com.zitadel.auth.internal.Json
import com.zitadel.auth.jose.ZitadelClaims
import java.time.Instant

/**
 * The part of the principal that both dialects share. A token without a subject is refused. A
 * caller is a person when its token shows a login, such as an authentication time, a context, a
 * method or a session. A machine is never a person, and a machine whose client is also its own
 * subject, or whose client is its user name, is a service.
 */
internal object Principals {
    /**
     * The principal of the claims, with the team and the roles that the dialect has read. The
     * audience shows the login only for a version that signs person tokens without a login claim,
     * and a delegation shows the login only for a version that names its delegations. A claim of an
     * unexpected type is ignored, so it never makes a caller a person.
     *
     * @throws ZitadelAuthException `token_invalid` when the claims name no subject
     */
    fun of(
        claims: ZitadelClaims,
        token: ZitadelAccessToken?,
        team: String?,
        roles: Map<String, List<ZitadelTeamId>>,
        audienceShowsLogin: Boolean,
        delegationShowsLogin: Boolean = false,
    ): ZitadelPrincipal {
        val id = claims.text("sub") ?: throw ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID)
        val clientId = claims.text("client_id")
        val authTime = claims.get("auth_time")
        val machine =
            clientId != null &&
                (clientId == id ||
                    (clientId == claims.get("username") && claims.text("sid") == null))
        val person =
            !machine &&
                (authTime is Number ||
                    claims.text("acr") != null ||
                    claims.texts("amr").isNotEmpty() ||
                    claims.text("sid") != null ||
                    (audienceShowsLogin &&
                        clientId != null &&
                        claims.texts("aud").contains(clientId)) ||
                    (delegationShowsLogin && claims.text("delegation_id") != null))
        val scopes =
            (claims.get("scope") as? String)?.split(" ")?.filter { it.isNotEmpty() }
                ?: claims.texts("scope")
        val actor = Json.text(Json.map(claims.get("act"))["sub"])
        return ZitadelPrincipal(
            kind = if (person) ZitadelPrincipalKind.USER else ZitadelPrincipalKind.SERVICE,
            id = ZitadelUserId.of(id),
            team = team?.let { ZitadelTeamId.of(it) },
            clientId = clientId?.let { ZitadelClientId.of(it) },
            roles = roles,
            scopes = scopes.map { ZitadelScope.of(it) },
            acr = claims.text("acr"),
            amr = claims.texts("amr"),
            authTime =
                (authTime as? Number)?.let {
                    Instant.ofEpochMilli((it.toDouble() * 1000).toLong())
                },
            actor = actor?.let { ZitadelUserId.of(it) },
            claims = claims,
            token = token,
        )
    }
}
