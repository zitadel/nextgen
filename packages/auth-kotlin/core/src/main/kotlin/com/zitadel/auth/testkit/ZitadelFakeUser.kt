package com.zitadel.auth.testkit

import com.zitadel.auth.config.ZitadelLifetime
import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.grant.ZitadelTokenSet
import com.zitadel.auth.identifier.ZitadelTeamId
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.session.ZitadelCookieSession
import com.zitadel.auth.session.ZitadelUserSession
import java.net.URI

/**
 * A user of [ZitadelFakeIssuer]: the subject, the team, the roles and scopes, and whether the user
 * has used a second factor. A service has no session. The class holds no secret of its own, so its
 * text form is safe to print. Each `with`, `inTeam` and `asService` call returns a new user and
 * leaves this one as it was.
 */
data class ZitadelFakeUser(
    val id: String,
    val team: String,
    val roles: List<String>,
    val scopes: List<String>,
    val mfa: Boolean,
    val service: Boolean,
) {
    /**
     * A user that is not a service. It is the same as the six-argument constructor with `service`
     * set to false.
     */
    constructor(
        id: String,
        team: String,
        roles: List<String>,
        scopes: List<String>,
        mfa: Boolean,
    ) : this(id, team, roles, scopes, mfa, false)

    companion object {
        /** The secret that seals the session cookie of [request]. */
        const val TEST_SECRET: String = "0123456789abcdef0123456789abcdef"

        /**
         * A user with the given id, in the team `team-1`, with no roles, no scopes and no second
         * factor. It is a person, not a service.
         */
        fun named(id: String): ZitadelFakeUser =
            ZitadelFakeUser(id, "team-1", emptyList(), emptyList(), false, false)

        /**
         * A logged-in session builder without a server, for tests of handlers. It has the id
         * `session-1`, the user `user-1`, and an access token `fake-access-token` that lasts an
         * hour from the clock.
         */
        fun session(clock: ZitadelClock): ZitadelUserSession.Builder =
            ZitadelUserSession.builder()
                .id("session-1")
                .userId("user-1")
                .tokens(
                    ZitadelTokenSet(
                        ZitadelAccessToken.of("fake-access-token"),
                        clock.now().plusSeconds(3600),
                        null,
                        null,
                        emptyList(),
                    ),
                )
                .createdAt(clock.now())
                .lastUsed(clock.now())
                .clock(clock)
    }

    /** A copy of this user with one more role, which is granted in the user's team. */
    fun withRole(role: String): ZitadelFakeUser = copy(roles = roles + role)

    /** A copy of this user with one more scope, which the token carries in its `scope` claim. */
    fun withScope(scope: String): ZitadelFakeUser = copy(scopes = scopes + scope)

    /**
     * A copy of this user in another team. The roles stay, and they are granted in the new team.
     */
    fun inTeam(next: String): ZitadelFakeUser = copy(team = next)

    /**
     * A copy of this user that has used a second factor, so the token carries `mfa` in its `amr`
     * claim.
     */
    fun withMfa(): ZitadelFakeUser = copy(mfa = true)

    /** A copy of this user as a service, which has a client id and no session. */
    fun asService(): ZitadelFakeUser = copy(service = true)

    /**
     * The claims of a token of this user. A person has an authentication time and a session id; a
     * service has a client id instead. A role belongs to the team of the user.
     */
    fun claims(): Map<String, Any?> {
        val claims = linkedMapOf<String, Any?>("sub" to id)
        if (service) {
            claims["client_id"] = id
        } else {
            claims["auth_time"] = 1_767_225_600L
            claims["sid"] = "session-of-$id"
        }
        if (mfa) {
            claims["amr"] = listOf("mfa")
        }
        if (scopes.isNotEmpty()) {
            claims["scope"] = scopes.joinToString(" ")
        }
        claims["urn:zitadel:iam:user:resourceowner:id"] = team
        claims["team_id"] = team
        val granted = linkedMapOf<String, Any?>()
        roles.forEach { role -> granted[role] = mapOf(team to "example.com") }
        if (granted.isNotEmpty()) {
            claims["urn:zitadel:iam:org:project:roles"] = granted
            claims["roles"] = roles.toList()
        }
        return claims
    }

    /**
     * A request to `https://app.example.com` with the given method and path, which carries the
     * session of this user in a cookie sealed with [TEST_SECRET]. The clock sets the times of the
     * session. A path that is not valid throws an exception from the JDK.
     */
    fun request(method: String, path: String, clock: ZitadelClock): ZitadelHttpRequest {
        val source =
            ZitadelCookieSession(
                ZitadelSealer(listOf(ZitadelSecret.of(TEST_SECRET))),
                ZitadelLifetime(3600, 86_400),
                clock,
                true,
            )
        val cookies =
            source.save(
                session(clock).userId(id).team(ZitadelTeamId.of(team)).claims(claims()).build(),
            )
        val cookie = cookies.joinToString("; ") { one -> one.split(";", limit = 2)[0] }
        val request =
            ZitadelHttpRequest.of(
                method,
                URI.create("https://app.example.com").resolve(path).toString(),
            )
        return request.withHeader("cookie", cookie)
    }
}
