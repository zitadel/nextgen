package com.zitadel.auth.session

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.grant.ZitadelTokenRenewer
import com.zitadel.auth.identifier.ZitadelTeamId
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelLocker
import com.zitadel.auth.port.ZitadelMemoryLocker
import com.zitadel.auth.resource.ZitadelSentToken
import java.net.URI
import java.time.Instant

/**
 * Opens the session of a request and renews its tokens. A session whose access token expires within
 * thirty seconds is renewed with its refresh token, under a lock for the session so that two
 * requests do not both renew it. A refused renewal ends a stored session and keeps the cookie of a
 * cookie session, so another server that holds a newer cookie is not overwritten. A request with a
 * Bearer or DPoP token is decided by that token alone, so no session is loaded for it. The renewer,
 * the login address and the locker may be null, and the defaults are the system clock, an in-memory
 * locker, and no login address.
 */
class ZitadelSessions(
    private val source: ZitadelUserSessionSource,
    private val renewer: ZitadelTokenRenewer?,
    clock: ZitadelClock?,
    loginUrl: ((ZitadelTeamId?, String?) -> URI?)?,
    locker: ZitadelLocker?,
    timeoutSeconds: Long,
) {
    private val clock: ZitadelClock = clock ?: ZitadelClock.SYSTEM
    private val loginUrl: (ZitadelTeamId?, String?) -> URI? = loginUrl ?: NO_LOGIN_URL
    private val locker: ZitadelLocker = locker ?: ZitadelMemoryLocker()
    private val leaseSeconds: Long = maxOf(1L, timeoutSeconds) * 3

    /**
     * The hosted source of the sessions, or null when the sessions are kept in a cookie or a store.
     */
    fun hosted(): ZitadelHostedSession? = source as? ZitadelHostedSession

    /**
     * The session of the request, after it is renewed when that is due. The result holds the
     * cookies to set on the response. A session that cannot be renewed is returned with its
     * failure, which is thrown when the tokens are used. A request with a Bearer or DPoP token
     * gives no session.
     */
    fun open(request: ZitadelHttpRequest): ZitadelOpenedSession {
        if (ZitadelSentToken.carries(request)) {
            return ZitadelOpenedSession.none()
        }
        if (source is ZitadelHostedSession) {
            return source.probe(request)
        }
        val loaded = source.load(request) ?: return noSession(request)
        val expires = loaded.tokens().expiresAt
        if (
            loaded.tokens().refreshToken == null && expires != null && !expires.isAfter(clock.now())
        ) {
            return ZitadelOpenedSession.none()
        }
        val stored = source as? ZitadelStoredSession
        if (stored != null && renewable(loaded)) {
            return locker.withLock("zitadel:session:" + loaded.id(), leaseSeconds, leaseSeconds) {
                val current = stored.read(loaded.id())
                if (current == null) ZitadelOpenedSession.none() else touch(current, renew(current))
            }
        }
        return touch(loaded, renew(loaded))
    }

    /**
     * The session of the request, without renewal. It is the same as
     * [ZitadelUserSessionSource.load] of the source.
     */
    fun load(request: ZitadelHttpRequest): ZitadelUserSession? = source.load(request)

    /**
     * No session for the request. A cookie session that has ended gives the cookies that clear it,
     * so the browser drops the expired cookie with the refusal.
     */
    private fun noSession(request: ZitadelHttpRequest): ZitadelOpenedSession {
        val expired = (source as? ZitadelCookieSession)?.expired(request).orEmpty()
        return ZitadelOpenedSession(null, expired)
    }

    private fun touch(session: ZitadelUserSession, next: ZitadelUserSession): ZitadelOpenedSession {
        if (next.storage.refused || temporary(next)) {
            return ZitadelOpenedSession(next, emptyList())
        }
        val stale = clock.now().toEpochMilli() - next.lastUsed().toEpochMilli() >= 60_000L
        if (next === session && !stale) {
            return ZitadelOpenedSession(session, emptyList())
        }
        val used = next.toBuilder().lastUsed(clock.now()).build()
        return ZitadelOpenedSession(used, source.save(used))
    }

    /**
     * Whether the last renewal failed for a reason that passes, such as a timeout or a 5xx of the
     * server. The session then still holds the tokens it had, so they must not be saved over the
     * store, where the newer tokens of another server may be.
     */
    private fun temporary(session: ZitadelUserSession): Boolean =
        session.unavailableFailure()?.code() == ZitadelErrorCode.SERVER_UNAVAILABLE

    private fun renewable(session: ZitadelUserSession): Boolean {
        val expires = session.tokens().expiresAt
        return session.tokens().refreshToken != null &&
            expires != null &&
            expires.toEpochMilli() - clock.now().toEpochMilli() <= 30_000L
    }

    /**
     * The cookies that carry the session after it was opened. A session whose renewal was refused
     * gives no cookie, because another server may hold the newer one.
     */
    fun save(session: ZitadelUserSession): List<String> {
        return if (session.storage.refused) emptyList() else source.save(session)
    }

    /** The cookies that end the session, as the source gives them. */
    fun end(session: ZitadelUserSession): List<String> = source.end(session)

    /**
     * The same session for its own team. Another team needs a new login, so the failure that is
     * thrown carries the login address for that team. The session is returned when the team is
     * already its own.
     */
    fun switchTeam(session: ZitadelUserSession, team: ZitadelTeamId): ZitadelUserSession {
        if (session.team() == team) {
            return session
        }
        throw ZitadelAuthException.loginRequired(loginUrl(team, session.storage.origin), null)
    }

    private fun renew(session: ZitadelUserSession): ZitadelUserSession {
        val expires = session.tokens().expiresAt
        val now = clock.now().toEpochMilli()
        val tokenRenewer = renewer
        if (tokenRenewer == null || expires == null || expires.toEpochMilli() - now > 30_000L) {
            return session
        }
        if (session.tokens().refreshToken == null) {
            if (expires.toEpochMilli() > now) {
                return session
            }
            val login = ZitadelAuthException.loginRequired(loginUrl(session.team(), null), null)
            return session.toBuilder().unavailable(login).build()
        }
        try {
            return session.toBuilder().tokens(tokenRenewer.renew(session.tokens())).build()
        } catch (e: ZitadelAuthException) {
            if (e.code() == ZitadelErrorCode.SERVER_UNAVAILABLE) {
                return session.toBuilder().unavailable(e).build()
            }
            if (e.code() != ZitadelErrorCode.RENEWAL_REFUSED) {
                throw e
            }
            return refused(session, expires, e)
        }
    }

    private fun refused(
        session: ZitadelUserSession,
        expires: Instant,
        error: ZitadelAuthException,
    ): ZitadelUserSession {
        val stored = source as? ZitadelStoredSession
        if (stored != null) {
            val other = stored.read(session.id())
            if (other != null && other.tokens().refreshToken != session.tokens().refreshToken) {
                return other
            }
            source.end(session)
            throw error
        }
        session.storage.refused = true
        val late = clock.now().toEpochMilli() - expires.toEpochMilli() >= 60_000L
        val failure =
            if (late) {
                ZitadelAuthException.loginRequired(loginUrl(session.team(), null), null)
            } else {
                ZitadelAuthException(ZitadelErrorCode.TRY_AGAIN)
            }
        return session.toBuilder().unavailable(failure).build()
    }

    private companion object {
        private val NO_LOGIN_URL: (ZitadelTeamId?, String?) -> URI? = { _, _ -> null }
    }
}
