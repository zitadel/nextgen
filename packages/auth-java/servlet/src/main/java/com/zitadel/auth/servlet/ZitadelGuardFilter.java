package com.zitadel.auth.servlet;

import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.guard.ZitadelGuard;
import com.zitadel.auth.guard.ZitadelGuardContext;
import com.zitadel.auth.guard.ZitadelGuardResult;
import com.zitadel.auth.guard.ZitadelProceed;
import com.zitadel.auth.guard.ZitadelRedirect;
import com.zitadel.auth.guard.ZitadelRefuse;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import jakarta.servlet.Filter;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.ServletRequest;
import jakarta.servlet.ServletResponse;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;

/** Lets a request through only if the guard does. The body stays unread for the application. */
public final class ZitadelGuardFilter implements Filter {
    private static final String PRINCIPAL = "com.zitadel.auth.principal";
    private final ZitadelGuard guard;

    public ZitadelGuardFilter(ZitadelGuard guard) {
        this.guard = guard;
    }

    @Override
    public void doFilter(ServletRequest servletRequest, ServletResponse servletResponse, FilterChain chain)
            throws IOException, ServletException {
        if (!(servletRequest instanceof HttpServletRequest request)
                || !(servletResponse instanceof HttpServletResponse response)) {
            throw new ServletException("an HTTP request is needed");
        }
        ZitadelHttpRequest found;
        try {
            found = ZitadelServlets.request(request, -1);
        } catch (IllegalArgumentException e) {
            response.setStatus(400);
            return;
        }
        ZitadelGuardContext context = new ZitadelGuardContext();
        ZitadelGuardResult result = guard.decide(found, context);
        context.cookies(found).forEach(cookie -> response.addHeader("set-cookie", cookie));
        if (result instanceof ZitadelProceed proceed) {
            proceed.headers().forEach(response::setHeader);
            if (proceed.principal() != null) {
                request.setAttribute(PRINCIPAL, proceed.principal());
            }
            chain.doFilter(request, response);
        } else if (result instanceof ZitadelRedirect redirect) {
            redirect.cookies().forEach(cookie -> response.addHeader("set-cookie", cookie));
            ZitadelServlets.write(ZitadelHttpResponse.redirect(redirect.location())
                    .withHeader("cache-control", "no-store"), response);
        } else if (result instanceof ZitadelRefuse refuse) {
            ZitadelServlets.write(refuse.toResponse(), response);
        }
    }

    /** The caller that a guard let through. */
    public static java.util.Optional<ZitadelPrincipal> principal(HttpServletRequest request) {
        return ZitadelServletFilter.principal(request);
    }
}
