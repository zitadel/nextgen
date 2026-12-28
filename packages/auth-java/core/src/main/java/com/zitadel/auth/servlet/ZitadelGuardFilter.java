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

/**
 * Lets a request through only if the guard does. The application can still read the body. A signed request has its
 * body read first; multipart parts of such a request are not available afterwards.
 */
public final class ZitadelGuardFilter implements Filter {
    private static final String PRINCIPAL = "com.zitadel.auth.principal";
    // An HTTP signature covers the body; one byte more than the library takes is refused.
    private static final int SIGNED_BODY = 1024 * 1024;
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
        boolean signed = request.getHeader("signature-input") != null;
        ZitadelHttpRequest found;
        try {
            found = ZitadelServlets.request(request, signed ? SIGNED_BODY : -1);
        } catch (IllegalArgumentException e) {
            response.setStatus(400);
            return;
        }
        ZitadelGuardContext context = request.getAttribute(ZitadelServletFilter.CONTEXT) instanceof ZitadelGuardContext
                shared ? shared : new ZitadelGuardContext();
        request.setAttribute(ZitadelServletFilter.CONTEXT, context);
        ZitadelGuardResult result = guard.decide(found, context);
        add(response, context.cookies(found));
        if (result instanceof ZitadelProceed proceed) {
            proceed.headers().forEach(response::setHeader);
            if (proceed.principal() != null) {
                request.setAttribute(PRINCIPAL, proceed.principal());
            }
            chain.doFilter(signed ? new ReplayedRequest(request, found.body()) : request, response);
        } else if (result instanceof ZitadelRedirect redirect) {
            add(response, ZitadelGuardContext.secured(found, redirect.cookies()));
            boolean cookies = !response.getHeaders("set-cookie").isEmpty();
            ZitadelServlets.write(ZitadelHttpResponse.redirect(redirect.location())
                    .withHeader("cache-control", cookies ? "private, no-store" : "no-store"), response);
        } else if (result instanceof ZitadelRefuse refuse) {
            ZitadelServlets.write(refuse.toResponse(), response);
        }
    }

    // The session filter in front may have written the cookie already.
    private static void add(HttpServletResponse response, java.util.List<String> cookies) {
        for (String cookie : cookies) {
            if (!response.getHeaders("set-cookie").contains(cookie)) {
                response.addHeader("set-cookie", cookie);
                response.setHeader("cache-control", "private, no-store");
            }
        }
    }

    /** The caller that a guard let through. */
    public static java.util.Optional<ZitadelPrincipal> principal(HttpServletRequest request) {
        return ZitadelServletFilter.principal(request);
    }
}
