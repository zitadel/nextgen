package com.zitadel.auth.guard;

import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.session.ZitadelOpenedSession;
import com.zitadel.auth.session.ZitadelSessions;
import com.zitadel.auth.session.ZitadelUserSession;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Map;

/**
 * The state of one request: its session, which is opened once, and what earlier guards proved.
 * Make one for each request and use it for every guard of that request.
 */
public final class ZitadelGuardContext {
    private ZitadelOpenedSession opened;
    private ZitadelAuthException undecided;
    ZitadelPrincipal principal;
    ZitadelUserSession session;
    final Map<ZitadelGuard, ZitadelProceed> passed = new IdentityHashMap<>();
    boolean checked;

    public ZitadelPrincipal principal() {
        return principal;
    }

    public ZitadelUserSession session() {
        return session;
    }

    public ZitadelOpenedSession open(ZitadelSessions sessions, ZitadelHttpRequest request) {
        if (opened == null) {
            if (undecided != null) {
                throw undecided;
            }
            try {
                opened = sessions.open(request);
            } catch (ZitadelAuthException e) {
                if (sessions.hosted() != null && e.code() == ZitadelErrorCode.SERVER_UNAVAILABLE) {
                    undecided = e;
                }
                throw e;
            }
        }
        return opened;
    }

    /** The cookies of the opened session, {@code Secure} except on loopback. */
    public List<String> cookies(ZitadelHttpRequest request) {
        return secured(request, opened == null ? List.of() : opened.cookies());
    }

    static List<String> secured(ZitadelHttpRequest request, List<String> cookies) {
        if (ZitadelGuards.isLoopback(request.url().getHost())) {
            return cookies;
        }
        return cookies.stream().map(c -> c.toLowerCase(java.util.Locale.ROOT).matches("(?s).*;\\s*secure\\s*(;.*)?")
                ? c : c + "; Secure").toList();
    }
}
