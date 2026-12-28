package com.zitadel.auth.jaxrs;

import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.guard.ZitadelGuardContext;
import com.zitadel.auth.middleware.ZitadelRouteHandler;
import com.zitadel.auth.middleware.ZitadelSessionMiddleware;
import com.zitadel.auth.port.ZitadelHttpRequest;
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
 * <p>Register an instance, or extend it with a {@code @Provider} class. It blocks: a container that runs
 * pre-matching filters on an event loop, such as Quarkus REST, needs the subclass without {@code @PreMatching}
 * and a resource of yours that matches the routes of the library. Those must be below the path of the Jakarta
 * REST application.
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
        ZitadelGuardContext guards = opened.context();
        context.setProperty(CONTEXT, guards);
        ZitadelJaxRs.signIn(context, opened.principal(), opened.session());
        ZitadelJaxRs.keep(context, opened.cookies(), java.util.Map.of());
    }

    @Override
    public void filter(ContainerRequestContext request, ContainerResponseContext response) {
        ZitadelJaxRs.finish(request, response);
    }
}
