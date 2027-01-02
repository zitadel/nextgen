package com.zitadel.auth.servlet;

import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.guard.ZitadelGuard;
import com.zitadel.auth.guard.ZitadelGuardContext;
import com.zitadel.auth.middleware.ZitadelRouteHandler;
import com.zitadel.auth.middleware.ZitadelSessionMiddleware;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.session.ZitadelUserSession;
import jakarta.servlet.Filter;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.ServletRequest;
import jakarta.servlet.ServletResponse;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import java.net.URI;
import java.util.List;
import java.util.Optional;

/**
 * Answers the login and logout routes and the hosted proxy, and opens the session of every other request. It
 * refuses nobody who is signed out: protect a page with a guard of {@link ZitadelAuth#guards()}.
 */
public final class ZitadelServletFilter implements Filter {
    private static final String SESSION = "com.zitadel.auth.session";
    private static final String PRINCIPAL = "com.zitadel.auth.principal";
    static final String CONTEXT = "com.zitadel.auth.context";
    private static final int ROUTE_BODY = 1024 * 1024;

    private final ZitadelRouteHandler routes;
    private final ZitadelSessionMiddleware middleware;
    private final ZitadelGuard own;

    public ZitadelServletFilter(ZitadelAuth auth) {
        this.routes = auth.routes();
        this.middleware = auth.middleware();
        this.own = auth.guards().login();
    }

    /** The session of the request, if the caller is signed in. */
    public static Optional<ZitadelUserSession> session(HttpServletRequest request) {
        return Optional.ofNullable((ZitadelUserSession) request.getAttribute(SESSION));
    }

    static void signIn(HttpServletRequest request, ZitadelPrincipal principal, ZitadelUserSession session) {
        request.setAttribute(SESSION, session);
        request.setAttribute(PRINCIPAL, principal);
    }

    /** The signed-in caller of the request. */
    public static Optional<ZitadelPrincipal> principal(HttpServletRequest request) {
        return Optional.ofNullable((ZitadelPrincipal) request.getAttribute(PRINCIPAL));
    }

    @Override
    public void doFilter(ServletRequest servletRequest, ServletResponse servletResponse, FilterChain chain)
            throws IOException, ServletException {
        if (!(servletRequest instanceof HttpServletRequest request)
                || !(servletResponse instanceof HttpServletResponse response)) {
            chain.doFilter(servletRequest, servletResponse);
            return;
        }
        boolean hosted = routes.hosted();
        String uri = request.getRequestURI();
        String context = request.getContextPath();
        String path = hosted && uri.startsWith(context) ? uri.substring(context.length()) : uri;
        boolean route = routes.handles(path);
        ZitadelHttpRequest found;
        try {
            // Only an own route reads the body, so that the application can still read it.
            found = ZitadelServlets.request(request, route ? ROUTE_BODY : -1);
        } catch (IllegalArgumentException e) {
            response.setStatus(400);
            return;
        }
        if (route) {
            if (found.body().length > ROUTE_BODY) {
                response.setStatus(413);
                return;
            }
            ZitadelHttpRequest forRoute = hosted && !path.equals(uri) ? found.withUrl(withPath(found, path)) : found;
            ZitadelServlets.write(routes.handle(forRoute), response);
            return;
        }
        // The guard filters behind this one take the context, so that the session is opened once.
        ZitadelGuardContext earlier = request.getAttribute(CONTEXT) instanceof ZitadelGuardContext shared ? shared : null;
        ZitadelSessionMiddleware.Opened opened = earlier == null ? middleware.open(found)
                : middleware.open(found, earlier);
        if (opened.response() != null) {
            ZitadelServlets.write(opened.response(), response);
            return;
        }
        if (earlier == null) {
            request.setAttribute(CONTEXT, opened.context());
        }
        if (earlier == null || !earlier.approvedBy(own)) {
            request.setAttribute(SESSION, opened.session());
            request.setAttribute(PRINCIPAL, opened.principal());
        }
        keep(response, opened.cookies());
        try {
            chain.doFilter(request, response);
        } finally {
            keep(response, opened.cookies());
        }
    }

    private static void keep(HttpServletResponse response, List<String> cookies) {
        if (cookies.isEmpty() || response.isCommitted()) {
            return;
        }
        List<String> present = response.getHeaders("set-cookie").stream().toList();
        cookies.stream().filter(cookie -> !present.contains(cookie))
                .forEach(cookie -> response.addHeader("set-cookie", cookie));
        response.setHeader("cache-control", "private, no-store");
    }

    private static URI withPath(ZitadelHttpRequest found, String path) {
        URI url = found.url();
        String query = url.getRawQuery();
        String rest = query == null ? "" : "?" + query;
        return URI.create(url.getScheme() + "://" + url.getRawAuthority() + path + rest);
    }
}
