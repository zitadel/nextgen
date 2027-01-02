package com.zitadel.auth.session;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.grant.ZitadelTokenRenewer;
import com.zitadel.auth.identifier.ZitadelTeamId;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelLocker;
import com.zitadel.auth.port.ZitadelMemoryLocker;
import com.zitadel.auth.resource.ZitadelSentToken;
import java.net.URI;
import java.time.Instant;
import java.util.List;
import java.util.Objects;
import java.util.function.BiFunction;

/** Opens the session of a request and renews its tokens. */
public final class ZitadelSessions {
    private final ZitadelUserSessionSource source;
    private final ZitadelTokenRenewer renewer;
    private final ZitadelClock clock;
    private final BiFunction<ZitadelTeamId, String, URI> loginUrl;
    private final ZitadelLocker locker;
    private final long leaseSeconds;

    /** {@code renewer}, {@code loginUrl} and {@code locker} may be null. */
    public ZitadelSessions(ZitadelUserSessionSource source, ZitadelTokenRenewer renewer, ZitadelClock clock,
            BiFunction<ZitadelTeamId, String, URI> loginUrl, ZitadelLocker locker, long timeoutSeconds) {
        this.source = source;
        this.renewer = renewer;
        this.clock = clock == null ? ZitadelClock.SYSTEM : clock;
        this.loginUrl = loginUrl == null ? (team, origin) -> null : loginUrl;
        this.locker = locker == null ? new ZitadelMemoryLocker() : locker;
        this.leaseSeconds = Math.max(1, timeoutSeconds) * 3;
    }

    /** The hosted source, or null. */
    public ZitadelHostedSession hosted() {
        return source instanceof ZitadelHostedSession hosted ? hosted : null;
    }

    /**
     * The session of the request. A request with a Bearer or DPoP token is decided by the token alone, so no session
     * is loaded for it.
     */
    public ZitadelOpenedSession open(ZitadelHttpRequest request) {
        if (ZitadelSentToken.carries(request)) {
            return ZitadelOpenedSession.none();
        }
        if (source instanceof ZitadelHostedSession hosted) {
            return hosted.probe(request);
        }
        ZitadelUserSession session = source.load(request);
        if (session == null) {
            // A session past its idle or maximum life is refused, and its cookie is cleared.
            return new ZitadelOpenedSession(null, expired(request));
        }
        if (session.tokens().refreshToken() == null && session.tokens().expiresAt() != null
                && !session.tokens().expiresAt().isAfter(clock.now())) {
            return ZitadelOpenedSession.none();
        }
        if (source instanceof ZitadelStoredSession stored && renewable(session)) {
            return locker.withLock("zitadel:session:" + session.id(), leaseSeconds, leaseSeconds, () -> {
                ZitadelUserSession current = stored.read(session.id());
                return current == null ? ZitadelOpenedSession.none() : touch(current, renew(current));
            });
        }
        return touch(session, renew(session));
    }

    public ZitadelUserSession load(ZitadelHttpRequest request) {
        return source.load(request);
    }

    /** The cookies that clear a refused session, so that the browser drops them. Only the cookie and stored sources have cookies of their own. */
    private List<String> expired(ZitadelHttpRequest request) {
        if (source instanceof ZitadelCookieSession cookie) {
            return cookie.expired(request);
        }
        if (source instanceof ZitadelStoredSession stored) {
            return stored.expired(request);
        }
        return List.of();
    }

    private ZitadelOpenedSession touch(ZitadelUserSession session, ZitadelUserSession next) {
        if (next.storage.refused) {
            return new ZitadelOpenedSession(next, List.of());
        }
        if (next != session && next.tokens() == session.tokens()) {
            return new ZitadelOpenedSession(next, List.of());
        }
        boolean stale = clock.now().toEpochMilli() - next.lastUsed().toEpochMilli() >= 60_000;
        if (next == session && !stale) {
            return new ZitadelOpenedSession(session, List.of());
        }
        ZitadelUserSession used = next.toBuilder().lastUsed(clock.now()).build();
        return new ZitadelOpenedSession(used, source.save(used));
    }

    private boolean renewable(ZitadelUserSession session) {
        Instant expires = session.tokens().expiresAt();
        return session.tokens().refreshToken() != null && expires != null
                && expires.toEpochMilli() - clock.now().toEpochMilli() <= 30_000;
    }

    public List<String> save(ZitadelUserSession session) {
        // After a refused renewal another server can hold the newer cookie, so none is written.
        return session.storage.refused ? List.of() : source.save(session);
    }

    public List<String> end(ZitadelUserSession session) {
        return source.end(session);
    }

    /** The same session for its own team; another team needs a new login. */
    public ZitadelUserSession switchTeam(ZitadelUserSession session, ZitadelTeamId team) {
        if (Objects.equals(session.team(), team)) {
            return session;
        }
        throw ZitadelAuthException.loginRequired(loginUrl.apply(team, session.storage.origin), null);
    }

    private ZitadelUserSession renew(ZitadelUserSession session) {
        Instant expires = session.tokens().expiresAt();
        long now = clock.now().toEpochMilli();
        if (renewer == null || expires == null || expires.toEpochMilli() - now > 30_000) {
            return session;
        }
        if (session.tokens().refreshToken() == null) {
            return expires.toEpochMilli() > now ? session : session.toBuilder().unavailable(
                    ZitadelAuthException.loginRequired(loginUrl.apply(session.team(), null), null)).build();
        }
        try {
            return session.toBuilder().tokens(renewer.renew(session.tokens())).build();
        } catch (ZitadelAuthException e) {
            if (e.code() == ZitadelErrorCode.SERVER_UNAVAILABLE) {
                return session.toBuilder().unavailable(e).build();
            }
            if (e.code() != ZitadelErrorCode.RENEWAL_REFUSED) {
                throw e;
            }
            return refused(session, expires, e);
        }
    }

    private ZitadelUserSession refused(ZitadelUserSession session, Instant expires, ZitadelAuthException error) {
        if (source instanceof ZitadelStoredSession stored) {
            ZitadelUserSession other = stored.read(session.id());
            if (other != null && !Objects.equals(other.tokens().refreshToken(), session.tokens().refreshToken())) {
                return other;
            }
            source.end(session);
            throw error;
        }
        session.storage.refused = true;
        boolean late = clock.now().toEpochMilli() - expires.toEpochMilli() >= 60_000;
        return session.toBuilder().unavailable(late
                ? ZitadelAuthException.loginRequired(loginUrl.apply(session.team(), null), null)
                : new ZitadelAuthException(ZitadelErrorCode.TRY_AGAIN)).build();
    }
}
