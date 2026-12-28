package com.zitadel.auth.jaxrs;

import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.session.ZitadelUserSession;
import jakarta.ws.rs.container.ContainerRequestContext;
import jakarta.ws.rs.container.ContainerResponseContext;
import jakarta.ws.rs.core.Response;
import jakarta.ws.rs.core.SecurityContext;
import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.io.SequenceInputStream;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;

/** Turns Jakarta REST requests and responses into those of the library, and reads the caller of a request. */
public final class ZitadelJaxRs {
    private static final String SESSION = "com.zitadel.auth.session";
    private static final String PRINCIPAL = "com.zitadel.auth.principal";
    private static final String COOKIES = "com.zitadel.auth.cookies";
    private static final String HEADERS = "com.zitadel.auth.headers";

    private ZitadelJaxRs() {
    }

    /**
     * The request with at most {@code limit + 1} bytes of its body, so that a body over the limit is still seen as
     * too large. A negative limit leaves the body unread; otherwise the application can still read all of it.
     */
    public static ZitadelHttpRequest request(ContainerRequestContext context, int limit) throws IOException {
        Map<String, List<String>> headers = new LinkedHashMap<>();
        context.getHeaders().forEach((name, values) -> headers.put(name, new ArrayList<>(values)));
        byte[] body = null;
        if (limit >= 0) {
            var stream = context.getEntityStream();
            body = stream.readNBytes(limit + 1);
            context.setEntityStream(new SequenceInputStream(new ByteArrayInputStream(body), stream));
        }
        return new ZitadelHttpRequest(context.getMethod(), context.getUriInfo().getRequestUri(), headers, body);
    }

    /** The whole response, for a resource method or {@code abortWith}. */
    public static Response response(ZitadelHttpResponse from) {
        Response.ResponseBuilder to = Response.status(from.status());
        from.headers().forEach((name, values) -> {
            // The container counts the length itself.
            if (!name.equalsIgnoreCase("content-length")) {
                values.forEach(value -> to.header(name, value));
            }
        });
        if (from.body().length > 0) {
            to.entity(from.body());
        }
        return to.build();
    }

    /** The session of the request, if the caller is signed in. */
    public static Optional<ZitadelUserSession> session(ContainerRequestContext context) {
        return Optional.ofNullable((ZitadelUserSession) context.getProperty(SESSION));
    }

    /** The signed-in caller of the request. */
    public static Optional<ZitadelPrincipal> principal(ContainerRequestContext context) {
        return Optional.ofNullable((ZitadelPrincipal) context.getProperty(PRINCIPAL));
    }

    /** The session of the caller, for a resource with {@code @Context SecurityContext}. */
    public static Optional<ZitadelUserSession> session(SecurityContext security) {
        return security.getUserPrincipal() instanceof ZitadelCaller caller
                ? Optional.ofNullable(caller.session()) : Optional.empty();
    }

    /** The caller, for a resource with {@code @Context SecurityContext}. */
    public static Optional<ZitadelPrincipal> principal(SecurityContext security) {
        return security.getUserPrincipal() instanceof ZitadelCaller caller
                ? Optional.of(caller.principal()) : Optional.empty();
    }

    /** Keeps the caller on the request. {@code principal} and {@code session} may be null. */
    static void signIn(ContainerRequestContext context, ZitadelPrincipal principal, ZitadelUserSession session) {
        // A principal comes with its own session, or with none for a caller with a token.
        if (session != null || principal != null) {
            context.setProperty(SESSION, session);
        }
        if (principal != null) {
            context.setProperty(PRINCIPAL, principal);
            boolean secure = context.getSecurityContext() != null && context.getSecurityContext().isSecure();
            context.setSecurityContext(new ZitadelCaller(principal, session).context(secure));
        }
    }

    /** Keeps what the response of the application gets. */
    @SuppressWarnings("unchecked")
    static void keep(ContainerRequestContext context, List<String> cookies, Map<String, String> headers) {
        List<String> all = new ArrayList<>(kept(context));
        cookies.stream().filter(cookie -> !all.contains(cookie)).forEach(all::add);
        context.setProperty(COOKIES, all);
        if (!headers.isEmpty()) {
            Map<String, String> merged = new LinkedHashMap<>();
            Object before = context.getProperty(HEADERS);
            if (before != null) {
                merged.putAll((Map<String, String>) before);
            }
            merged.putAll(headers);
            context.setProperty(HEADERS, merged);
        }
    }

    @SuppressWarnings("unchecked")
    private static List<String> kept(ContainerRequestContext context) {
        Object cookies = context.getProperty(COOKIES);
        return cookies == null ? List.of() : (List<String>) cookies;
    }

    /** Adds the kept cookies and headers, once. */
    @SuppressWarnings("unchecked")
    static void finish(ContainerRequestContext request, ContainerResponseContext response) {
        Object headers = request.getProperty(HEADERS);
        if (headers != null) {
            ((Map<String, String>) headers).forEach((name, value) -> {
                if (!response.getHeaders().containsKey(name)) {
                    response.getHeaders().putSingle(name, value);
                }
            });
        }
        List<String> cookies = kept(request);
        if (cookies.isEmpty()) {
            return;
        }
        List<Object> present = response.getHeaders().get("set-cookie");
        List<String> have = present == null ? List.of() : present.stream().map(String::valueOf).toList();
        cookies.stream().filter(cookie -> !have.contains(cookie))
                .forEach(cookie -> response.getHeaders().add("set-cookie", cookie));
        response.getHeaders().putSingle("cache-control", "private, no-store");
    }
}
