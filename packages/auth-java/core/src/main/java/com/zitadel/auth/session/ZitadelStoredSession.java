package com.zitadel.auth.session;

import com.zitadel.auth.config.ZitadelLifetime;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelSessionId;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttpRequest;
import java.util.List;
import java.util.function.Supplier;

/** The session in a store, and its sealed ID in a cookie. */
public final class ZitadelStoredSession implements ZitadelUserSessionSource {
    private final ZitadelUserSessionStore store;
    private final ZitadelSealer sealer;
    private final ZitadelLifetime lifetime;
    private final ZitadelClock clock;
    private final boolean secure;

    public ZitadelStoredSession(ZitadelUserSessionStore store, ZitadelSealer sealer, ZitadelLifetime lifetime,
            ZitadelClock clock, boolean secure) {
        this.store = store;
        this.sealer = sealer;
        this.lifetime = lifetime;
        this.clock = clock;
        this.secure = secure;
    }

    /** The index of the store, or null. */
    public ZitadelSessionIndex index() {
        return store instanceof ZitadelSessionIndex index ? index : null;
    }

    private static <T> T stored(Supplier<T> work) {
        try {
            return work.get();
        } catch (ZitadelAuthException e) {
            throw e;
        } catch (RuntimeException e) {
            throw new ZitadelAuthException(ZitadelErrorCode.STORE_UNAVAILABLE, e);
        }
    }

    @Override
    public ZitadelUserSession load(ZitadelHttpRequest request) {
        String id = sessionId(request);
        return id == null ? null : read(ZitadelSessionId.of(id));
    }

    /**
     * The cookie that clears a session which the request carries but which is past its idle or maximum life. Any
     * other request gets none.
     */
    List<String> expired(ZitadelHttpRequest request) {
        String id = sessionId(request);
        ZitadelUserSession session = id == null ? null : unended(ZitadelSessionId.of(id));
        return session != null && ZitadelCookieSession.ended(session, lifetime, clock.now())
                ? List.of(ZitadelCookie.set(ZitadelCookie.name(ZitadelCookieSession.NAME, secure), "", 0L, secure))
                : List.of();
    }

    public ZitadelUserSession read(ZitadelSessionId id) {
        ZitadelUserSession session = unended(id);
        if (session == null || ZitadelCookieSession.ended(session, lifetime, clock.now())) {
            return null;
        }
        session.storage.stored = true;
        return session;
    }

    private String sessionId(ZitadelHttpRequest request) {
        String value = request.cookie(ZitadelCookie.name(ZitadelCookieSession.NAME, secure));
        return value == null ? null : sealer.open("session-id", value);
    }

    /** The session of the record with the ID, whatever its life. */
    private ZitadelUserSession unended(ZitadelSessionId id) {
        ZitadelUserSessionRecord record = stored(() -> store.read(id));
        String plain = record == null ? null : sealer.open("session", record.data());
        ZitadelUserSession session = plain == null ? null : ZitadelUserSession.decode(plain, clock);
        return session == null || !session.id().equals(id) ? null : session;
    }

    @Override
    public List<String> save(ZitadelUserSession session) {
        ZitadelUserSessionRecord record = new ZitadelUserSessionRecord(session.id(), session.userId(),
                session.serverSessionId(), sealer.seal("session", session.encode()),
                session.createdAt().plusSeconds(lifetime.maxSeconds()));
        if (session.storage.stored) {
            if (!stored(() -> store.updateIfPresent(record))) {
                throw ZitadelAuthException.loginRequired(null, null);
            }
        } else {
            stored(() -> {
                store.create(record);
                return null;
            });
            session.storage.stored = true;
        }
        return List.of(ZitadelCookie.set(ZitadelCookie.name(ZitadelCookieSession.NAME, secure),
                sealer.seal("session-id", session.id().value()),
                ZitadelCookieSession.remaining(session, lifetime, clock.now()), secure));
    }

    @Override
    public List<String> end(ZitadelUserSession session) {
        stored(() -> {
            store.delete(session.id());
            return null;
        });
        return List.of(ZitadelCookie.set(ZitadelCookie.name(ZitadelCookieSession.NAME, secure), "", 0L, secure));
    }
}
