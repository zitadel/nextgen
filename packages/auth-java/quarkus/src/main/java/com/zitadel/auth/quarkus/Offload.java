package com.zitadel.auth.quarkus;

import io.vertx.core.Context;
import io.vertx.core.Vertx;
import jakarta.ws.rs.container.ContainerRequestContext;
import jakarta.ws.rs.container.ContainerRequestFilter;
import jakarta.ws.rs.container.ContainerResponseContext;
import jakarta.ws.rs.container.ContainerResponseFilter;
import java.io.IOException;
import org.jboss.resteasy.reactive.server.spi.ResteasyReactiveContainerRequestContext;

/**
 * Runs a filter of the library, which may block, on a worker thread. Quarkus REST runs the filters of a resource
 * method that does not block, such as one that returns {@code Uni}, on the event loop.
 */
class Offload implements ContainerRequestFilter, ContainerResponseFilter {
    private final ContainerRequestFilter filter;

    Offload(ContainerRequestFilter filter) {
        this.filter = filter;
    }

    @Override
    public void filter(ContainerRequestContext context) throws IOException {
        if (!Context.isOnEventLoopThread()) {
            filter.filter(context);
            return;
        }
        var suspended = (ResteasyReactiveContainerRequestContext) context;
        suspended.suspend();
        Vertx.currentContext().executeBlocking(() -> {
            filter.filter(context);
            return null;
        }, false).onComplete(done -> {
            if (done.failed()) {
                suspended.resume(done.cause());
            } else {
                suspended.resume();
            }
        });
    }

    @Override
    public void filter(ContainerRequestContext request, ContainerResponseContext response) throws IOException {
        if (filter instanceof ContainerResponseFilter after) {
            after.filter(request, response);
        }
    }
}
