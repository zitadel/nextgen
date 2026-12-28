package com.zitadel.auth.quarkus;

import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.middleware.ZitadelRouteHandler;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import io.vertx.core.buffer.Buffer;
import io.vertx.core.http.HttpServerResponse;
import io.vertx.ext.web.Router;
import io.vertx.ext.web.RoutingContext;
import io.vertx.ext.web.handler.BodyHandler;
import jakarta.enterprise.context.ApplicationScoped;
import jakarta.enterprise.event.Observes;
import jakarta.inject.Inject;
import java.net.URI;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/**
 * Answers the login and logout routes and the hosted proxy on a worker thread. They are routes of the HTTP server,
 * not of Quarkus REST, so they do not depend on {@code quarkus.rest.path}. Needs a bean of type {@link ZitadelAuth}.
 */
@ApplicationScoped
public class ZitadelQuarkusRoutes {
    private static final int BODY = 1024 * 1024;
    // Before the routes of the application.
    private static final int ORDER = -100;

    @Inject
    ZitadelAuth auth;

    void register(@Observes Router router) {
        ZitadelRouteHandler routes = auth.routes();
        BodyHandler body = BodyHandler.create().setHandleFileUploads(false).setBodyLimit(BODY);
        router.route().order(ORDER).handler(context -> {
            if (routes.handles(context.request().path())) {
                body.handle(context);
            } else {
                context.next();
            }
        });
        router.route().order(ORDER + 1).handler(context -> {
            if (!routes.handles(context.request().path())) {
                context.next();
                return;
            }
            context.vertx().executeBlocking(() -> routes.handle(request(context)), false)
                    .onSuccess(response -> write(response, context.response()))
                    .onFailure(context::fail);
        });
    }

    private static ZitadelHttpRequest request(RoutingContext context) {
        Map<String, List<String>> headers = new LinkedHashMap<>();
        context.request().headers().names()
                .forEach(name -> headers.put(name, context.request().headers().getAll(name)));
        Buffer body = context.body().buffer();
        return new ZitadelHttpRequest(context.request().method().name(), URI.create(context.request().absoluteURI()),
                headers, body == null ? null : body.getBytes());
    }

    private static void write(ZitadelHttpResponse from, HttpServerResponse to) {
        to.setStatusCode(from.status());
        from.headers().forEach((name, values) -> {
            // The server counts the length itself.
            if (!name.equalsIgnoreCase("content-length")) {
                values.forEach(value -> to.headers().add(name, value));
            }
        });
        to.end(Buffer.buffer(from.body()));
    }
}
