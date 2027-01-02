package com.zitadel.auth.middleware;

import com.zitadel.auth.dialect.ZitadelDialect;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.guard.ZitadelGuardContext;
import com.zitadel.auth.guard.ZitadelGuards;
import com.zitadel.auth.guard.ZitadelRefuse;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.proxy.ZitadelHostedProxy;
import com.zitadel.auth.session.ZitadelSessions;
import com.zitadel.auth.session.ZitadelUserSession;
import java.util.List;
import java.util.Set;
import java.util.stream.Collectors;

/** Opens the session of every request; it refuses nobody who is signed out. */
public final class ZitadelSessionMiddleware {
    private final ZitadelSessions sessions;
    private final ZitadelDialect dialect;

    /** {@code dialect} may be null. */
    public ZitadelSessionMiddleware(ZitadelSessions sessions, ZitadelDialect dialect) {
        this.sessions = sessions;
        this.dialect = dialect;
    }

    /**
     * What happens with a request. With {@code response} set, answer with it. Otherwise handle the request and add
     * the {@code cookies} with {@link #withSessionCookies}.
     */
    public record Opened(ZitadelHttpResponse response, ZitadelPrincipal principal, ZitadelUserSession session,
            ZitadelGuardContext context, List<String> cookies) {
    }

    /** The answer of the handler with the cookies of the session, not to be cached. */
    public static ZitadelHttpResponse withSessionCookies(ZitadelHttpResponse response, List<String> cookies) {
        if (cookies.isEmpty()) {
            return response;
        }
        ZitadelHttpResponse out = response;
        // A cookie that the handler writes itself wins.
        Set<String> present = response.headerValues("set-cookie").stream()
                .map(ZitadelSessionMiddleware::cookieName).collect(Collectors.toSet());
        for (String cookie : cookies) {
            if (!present.contains(cookieName(cookie))) {
                out = out.addHeader("set-cookie", cookie);
            }
        }
        return out.withHeader("cache-control", "private, no-store");
    }

    private static String cookieName(String cookie) {
        return cookie.split("=", 2)[0].strip();
    }

    public Opened open(ZitadelHttpRequest request) {
        ZitadelGuardContext context = new ZitadelGuardContext();
        boolean hosted = sessions.hosted() != null;
        if (hosted && ownRoute(request.url().getPath())) {
            return new Opened(null, null, null, context, List.of());
        }
        if (ZitadelGuards.crossSite(request, sessions, false) != null) {
            return new Opened(null, null, null, context, List.of());
        }
        ZitadelUserSession session = null;
        try {
            session = context.open(sessions, request).session();
        } catch (ZitadelAuthException e) {
            boolean open = hosted && e.code() == ZitadelErrorCode.SERVER_UNAVAILABLE;
            if (!open && e.code() != ZitadelErrorCode.RENEWAL_REFUSED) {
                ZitadelHttpResponse refused = ZitadelRefuse.from(e, false).toResponse();
                return new Opened(refused, null, null, context, List.of());
            }
        }
        boolean usable = true;
        if (session != null) {
            try {
                session.accessToken();
            } catch (ZitadelAuthException e) {
                usable = false;
                if (e.code() == ZitadelErrorCode.TRY_AGAIN) {
                    ZitadelHttpResponse response = ZitadelHttpResponse.of(503).withHeader("retry-after", "5");
                    return new Opened(withSessionCookies(response, context.cookies(request)), null, null, context,
                            List.of());
                }
            }
        }
        ZitadelPrincipal principal = null;
        try {
            principal = !usable || dialect == null || session == null ? null : session.principal(dialect);
        } catch (RuntimeException e) {
            // A session without a usable principal is still a session.
        }
        context.claim(principal, session);
        return new Opened(null, principal, session, context, context.cookies(request));
    }

    /**
     * Opens the session of a request that already has the record of an earlier guard or session. It answers 403
     * for another caller than that one.
     */
    public Opened open(ZitadelHttpRequest request, ZitadelGuardContext earlier) {
        Opened found = open(request);
        if (found.response() != null) {
            return found;
        }
        if (!earlier.claim(found.principal(), found.session())) {
            ZitadelHttpResponse refused = withSessionCookies(ZitadelHttpResponse.of(403), found.cookies());
            return new Opened(refused, null, null, earlier, List.of());
        }
        return new Opened(null, found.principal(), found.session(), earlier, found.cookies());
    }

    private static boolean ownRoute(String path) {
        return path.startsWith(ZitadelHostedProxy.PATH + "/") || path.startsWith(ZitadelHostedProxy.WELL_KNOWN)
                || path.equals("/auth/logout");
    }
}
