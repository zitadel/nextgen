package com.zitadel.auth.session;

import com.zitadel.auth.config.ZitadelLifetime;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttpRequest;
import java.time.Instant;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;

/** The whole session in a sealed cookie, in chunks when it is large. */
public final class ZitadelCookieSession implements ZitadelUserSessionSource {
    static final String NAME = "zitadel-session";
    private static final int CHUNK = 4000;
    private static final int MAX_CHUNKS = 9;

    private final ZitadelSealer sealer;
    private final ZitadelLifetime lifetime;
    private final ZitadelClock clock;
    private final boolean secure;

    public ZitadelCookieSession(ZitadelSealer sealer, ZitadelLifetime lifetime, ZitadelClock clock, boolean secure) {
        this.sealer = sealer;
        this.lifetime = lifetime;
        this.clock = clock;
        this.secure = secure;
    }

    static boolean ended(ZitadelUserSession session, ZitadelLifetime lifetime, Instant now) {
        return !now.isBefore(session.createdAt().plusSeconds(lifetime.maxSeconds()))
                || !now.isBefore(session.lastUsed().plusSeconds(lifetime.idleSeconds()));
    }

    static long remaining(ZitadelUserSession session, ZitadelLifetime lifetime, Instant now) {
        return Math.max(1, Math.floorDiv(session.createdAt().toEpochMilli() - now.toEpochMilli(), 1000)
                + lifetime.maxSeconds());
    }

    @Override
    public ZitadelUserSession load(ZitadelHttpRequest request) {
        ZitadelUserSession session = read(request);
        if (session == null || ended(session, lifetime, clock.now())) {
            return null;
        }
        session.storage.stored = true;
        return session;
    }

    /**
     * The cookies that clear a session which the request carries but which is past its idle or maximum life. Any
     * other request gets none.
     */
    List<String> expired(ZitadelHttpRequest request) {
        ZitadelUserSession session = read(request);
        return session != null && ended(session, lifetime, clock.now()) ? clear() : List.of();
    }

    /** The session of the cookies of the request, whatever its life. */
    private ZitadelUserSession read(ZitadelHttpRequest request) {
        Map<String, String> cookies = request.cookies();
        String name = ZitadelCookie.name(NAME, secure);
        StringBuilder value = new StringBuilder(cookies.getOrDefault(name, ""));
        int chunks = 0;
        if (value.isEmpty()) {
            for (int i = 1; i <= MAX_CHUNKS && cookies.containsKey(name + "." + i); i++) {
                value.append(cookies.get(name + "." + i));
                chunks = i;
            }
        }
        String plain = value.isEmpty() ? null : sealer.open("session", value.toString());
        ZitadelUserSession session = plain == null ? null : ZitadelUserSession.decode(plain, clock);
        if (session != null) {
            session.storage.chunks = chunks;
        }
        return session;
    }

    @Override
    public List<String> save(ZitadelUserSession session) {
        String value = sealer.seal("session", session.encode());
        if (value.length() > CHUNK * MAX_CHUNKS) {
            throw new ZitadelAuthException(ZitadelErrorCode.SESSION_TOO_LARGE);
        }
        String name = ZitadelCookie.name(NAME, secure);
        long age = remaining(session, lifetime, clock.now());
        int old = session.storage.chunks;
        List<String> out = new ArrayList<>();
        int used = 0;
        if (value.length() <= CHUNK) {
            out.add(ZitadelCookie.set(name, value, age, secure));
        } else {
            for (; used * CHUNK < value.length(); used++) {
                String part = value.substring(used * CHUNK, Math.min((used + 1) * CHUNK, value.length()));
                out.add(ZitadelCookie.set(name + "." + (used + 1), part, age, secure));
            }
            out.add(ZitadelCookie.set(name, "", 0L, secure));
        }
        int last = session.storage.stored ? old : MAX_CHUNKS;
        for (int i = used + 1; i <= last; i++) {
            out.add(ZitadelCookie.set(name + "." + i, "", 0L, secure));
        }
        session.storage.chunks = used;
        return out;
    }

    @Override
    public List<String> end(ZitadelUserSession session) {
        return clear();
    }

    /** The {@code Set-Cookie} values that clear the cookie and every one of its chunks. */
    private List<String> clear() {
        String name = ZitadelCookie.name(NAME, secure);
        List<String> out = new ArrayList<>();
        out.add(ZitadelCookie.set(name, "", 0L, secure));
        for (int i = 1; i <= MAX_CHUNKS; i++) {
            out.add(ZitadelCookie.set(name + "." + i, "", 0L, secure));
        }
        return out;
    }
}
