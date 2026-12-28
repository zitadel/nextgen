package com.zitadel.auth.jaxrs;

import com.zitadel.auth.guard.ZitadelGuard;
import com.zitadel.auth.guard.ZitadelGuardContext;
import com.zitadel.auth.guard.ZitadelGuardResult;
import com.zitadel.auth.guard.ZitadelProceed;
import com.zitadel.auth.guard.ZitadelRedirect;
import com.zitadel.auth.guard.ZitadelRefuse;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import jakarta.ws.rs.container.ContainerRequestContext;
import jakarta.ws.rs.container.ContainerRequestFilter;
import jakarta.ws.rs.container.ContainerResponseContext;
import jakarta.ws.rs.container.ContainerResponseFilter;
import java.io.IOException;

/**
 * Lets a request through only if the guard does. Register it for all resources, or use
 * {@link ZitadelGuardFeature} for some. The application can still read the body. Register it with
 * {@code Priorities.AUTHENTICATION}, so that the role checks of the container see the caller. A container takes
 * one instance of a class: combine several guards with {@code ZitadelAllGuards}.
 */
public class ZitadelGuardFilter implements ContainerRequestFilter, ContainerResponseFilter {
    // An HTTP signature covers the body; one byte more than the library takes is refused.
    private static final int SIGNED_BODY = 1024 * 1024;

    private final ZitadelGuard guard;

    public ZitadelGuardFilter(ZitadelGuard guard) {
        this.guard = guard;
    }

    @Override
    public void filter(ContainerRequestContext context) throws IOException {
        boolean signed = context.getHeaders().getFirst("signature-input") != null;
        ZitadelHttpRequest found = ZitadelJaxRs.request(context, signed ? SIGNED_BODY : -1);
        // The context of the session filter, so that the session is opened once.
        ZitadelGuardContext guards = context.getProperty(ZitadelJaxRsFilter.CONTEXT) instanceof ZitadelGuardContext
                shared ? shared : new ZitadelGuardContext();
        context.setProperty(ZitadelJaxRsFilter.CONTEXT, guards);
        ZitadelGuardResult result = guards.approve(guard, guard.decide(found, guards));
        ZitadelJaxRs.keep(context, guards.cookies(found),
                result instanceof ZitadelProceed proceed ? proceed.headers() : java.util.Map.of());
        if (result instanceof ZitadelProceed proceed) {
            ZitadelJaxRs.signIn(context, proceed.principal(), proceed.session());
        } else if (result instanceof ZitadelRedirect redirect) {
            ZitadelJaxRs.keep(context, ZitadelGuardContext.secured(found, redirect.cookies()), java.util.Map.of());
            context.abortWith(ZitadelJaxRs.response(ZitadelHttpResponse.redirect(redirect.location())
                    .withHeader("cache-control", "no-store")));
        } else if (result instanceof ZitadelRefuse refuse) {
            context.abortWith(ZitadelJaxRs.response(refuse.toResponse()));
        } else {
            // A guard without a decision lets nobody through.
            context.abortWith(ZitadelJaxRs.response(ZitadelHttpResponse.of(500)));
        }
    }

    @Override
    public void filter(ContainerRequestContext request, ContainerResponseContext response) {
        ZitadelJaxRs.finish(request, response);
    }
}
