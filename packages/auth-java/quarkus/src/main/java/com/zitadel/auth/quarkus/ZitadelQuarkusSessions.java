package com.zitadel.auth.quarkus;

import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.jaxrs.ZitadelJaxRsFilter;
import jakarta.annotation.Priority;
import jakarta.inject.Inject;
import jakarta.ws.rs.Priorities;
import jakarta.ws.rs.container.ContainerRequestContext;
import jakarta.ws.rs.container.ContainerRequestFilter;
import jakarta.ws.rs.container.ContainerResponseContext;
import jakarta.ws.rs.container.ContainerResponseFilter;
import jakarta.ws.rs.ext.Provider;
import java.io.IOException;

/** Opens the session of every request of a resource, as {@link ZitadelJaxRsFilter} does, but never on the event loop. */
@Provider
// Before the guards, which have the last word on who the caller is.
@Priority(Priorities.AUTHENTICATION - 100)
public class ZitadelQuarkusSessions implements ContainerRequestFilter, ContainerResponseFilter {
    private final Offload filter;

    @Inject
    public ZitadelQuarkusSessions(ZitadelAuth auth) {
        this.filter = new Offload(new ZitadelJaxRsFilter(auth));
    }

    @Override
    public void filter(ContainerRequestContext context) throws IOException {
        filter.filter(context);
    }

    @Override
    public void filter(ContainerRequestContext request, ContainerResponseContext response) throws IOException {
        filter.filter(request, response);
    }
}
