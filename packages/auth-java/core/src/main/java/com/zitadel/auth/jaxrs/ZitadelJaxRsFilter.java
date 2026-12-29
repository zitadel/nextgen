package com.zitadel.auth.jaxrs;

import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.guard.ZitadelGuardContext;
import com.zitadel.auth.middleware.ZitadelRouteHandler;
import com.zitadel.auth.middleware.ZitadelSessionMiddleware;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import jakarta.ws.rs.container.ContainerRequestContext;
import jakarta.ws.rs.container.ContainerRequestFilter;
import jakarta.ws.rs.container.ContainerResponseContext;
import jakarta.ws.rs.container.ContainerResponseFilter;
import jakarta.ws.rs.container.PreMatching;
import java.io.IOException;

/**
 * Answers the login and logout routes and the hosted proxy, and opens the session of every other request. It
 * refuses nobody who is signed out: protect a resource with a guard of {@link ZitadelAuth#guards()}.
 *
 * <p>Register an instance, or extend it with a {@code @Provider} class. It blocks, so Quarkus REST, which runs
 * pre-matching filters on an event loop, is not supported. It sees only requests below the path of the Jakarta REST
 * application: set the redirect URL below that path. The hosted proxy needs the application at the root.
 */
@PreMatching
public class ZitadelJaxRsFilter implements ContainerRequestFilter, ContainerResponseFilter {
    static final String CONTEXT = "com.zitadel.auth.context";
    private static final int ROUTE_BODY = 1024 * 1024;

    private final ZitadelRouteHandler routes;
    private final ZitadelSessionMiddleware middleware;

    public ZitadelJaxRsFilter(ZitadelAuth auth) {
        this.routes = auth.routes();
        this.middleware = auth.middleware();
    }

    @Override
    public void filter(ContainerRequestContext context) throws IOException {
        String path = context.getUriInfo().getRequestUri().getRawPath();
        boolean route = routes.handles(path);
        // Only an own route reads the body, so that the application can still read it.
        ZitadelHttpRequest found = ZitadelJaxRs.request(context, route ? ROUTE_BODY : -1);
        if (route) {
            context.abortWith(ZitadelJaxRs.response(routes.handle(found)));
            return;
        }
        ZitadelSessionMiddleware.Opened opened = middleware.open(found);
        if (opened.response() != null) {
            context.abortWith(ZitadelJaxRs.response(opened.response()));
            return;
        }
        ZitadelGuardContext earlier = context.getProperty(CONTEXT) instanceof ZitadelGuardContext shared
                && shared.approved() ? shared : null;
        if (earlier != null && !earlier.claim(opened.principal(), opened.session())) {
            context.abortWith(ZitadelJaxRs.response(ZitadelSessionMiddleware.withSessionCookies(
                    ZitadelHttpResponse.of(403), opened.cookies())));
            return;
        }
        if (earlier == null) {
            context.setProperty(CONTEXT, opened.context());
        }
        ZitadelJaxRs.signIn(context, opened.principal(), opened.session());
        ZitadelJaxRs.keep(context, opened.cookies(), java.util.Map.of());
    }

    @Override
    public void filter(ContainerRequestContext request, ContainerResponseContext response) {
        ZitadelJaxRs.finish(request, response);
    }
}
