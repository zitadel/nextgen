package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.failure.ZitadelAuthException;
import org.junit.jupiter.api.Test;
import com.sun.net.httpserver.HttpServer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.port.ZitadelJdkHttp;
import com.zitadel.auth.session.ZitadelHostedSession;
import com.zitadel.auth.session.ZitadelUserSession;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.util.concurrent.atomic.AtomicBoolean;

/** The session server of the next generation is not in the mock server, so a small server stands for it. */
class HostedSessionSpec {
    private static final String SIGNED_IN = "zitadel_session_p1=good";

    private record Hosted(App app, HttpServer api) {
    }

    /** An application in the hosted mode: a project and no client, with the session server behind it. */
    private static Hosted hosted() throws IOException {
        AtomicBoolean ended = new AtomicBoolean();
        HttpServer api = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        api.createContext("/", exchange -> {
            String cookie = exchange.getRequestHeaders().getFirst("cookie");
            boolean known = !ended.get() && cookie != null && cookie.contains("zitadel_session=good");
            int status;
            byte[] body;
            if (known && "DELETE".equals(exchange.getRequestMethod())) {
                ended.set(true);
                status = 204;
                body = new byte[0];
            } else if (!known) {
                status = 401;
                body = "{}".getBytes();
            } else if (exchange.getRequestURI().getPath().endsWith("/csrf")) {
                status = 200;
                body = "{\"csrf_token\":\"c\"}".getBytes();
            } else {
                status = 200;
                body = "{\"user_id\":\"ada\",\"session_id\":\"s1\",\"project_id\":\"p1\"}".getBytes();
            }
            exchange.getResponseHeaders().set("content-type", "application/json");
            exchange.sendResponseHeaders(status, body.length == 0 ? -1 : body.length);
            if (body.length > 0) {
                exchange.getResponseBody().write(body);
            }
            exchange.close();
        });
        api.start();
        String server = "http://127.0.0.1:" + api.getAddress().getPort();
        App a = new App(base -> new ZitadelAuth(ZitadelAuthConfig.builder().issuer(server).projectId("p1")
                .projectSecret("s".repeat(32)).loginPath("/login").build(), ZitadelAuthOptions.builder().build()));
        a.on("/orders", a.auth.guards().login(), (request, context) -> ZitadelHttpResponse.of(200,
                context.open(a.auth.sessions(), request).session().userId().value()));
        return new Hosted(a, api);
    }

    private static ZitadelUserSession load(String project) throws Exception {
        HttpServer sessions = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        sessions.createContext("/", exchange -> {
            byte[] body = ("{\"session_id\":\"s1\",\"project_id\":\"" + project + "\",\"user_id\":\"ada\"}")
                    .getBytes();
            exchange.getResponseHeaders().set("content-type", "application/json");
            exchange.sendResponseHeaders(200, body.length);
            exchange.getResponseBody().write(body);
            exchange.close();
        });
        sessions.start();
        try {
            var hosted = new ZitadelHostedSession(ZitadelProjectId.of("p1"), ZitadelSecret.of(SEAL),
                    new ZitadelJdkHttp(), ZitadelClock.SYSTEM)
                    .forServer("http://127.0.0.1:" + sessions.getAddress().getPort(), true, false, false, java.time.Duration.ofSeconds(10));
            return hosted.load(ZitadelHttpRequest.get("http://localhost/")
                    .withHeader("cookie", "zitadel_session_p1=token"));
        } finally {
            sessions.stop(0);
        }
    }

    @Test
    void sendsAVisitorToTheLoginPageOfTheApplication() throws IOException {
        Hosted h = hosted();
        try {
            assertEquals("/login?next=%2Forders", h.app().send("GET", "/orders", null, null).header("location"));
        } finally {
            h.api().stop(0);
        }
    }

    @Test
    void namesTheSignedInUser() throws IOException {
        Hosted h = hosted();
        try {
            assertEquals("ada", h.app().send("GET", "/orders", null, null, "cookie", SIGNED_IN,
                    "sec-fetch-site", "same-origin").body());
        } finally {
            h.api().stop(0);
        }
    }

    @Test
    void copiesTheSessionOfTheServerThroughTheProxy() throws IOException {
        Hosted h = hosted();
        try {
            var found = h.app().send("GET", "/__nextgen/api/v1/projects/p1/sessions/me", null, null,
                    "cookie", "zitadel_session=good");
            assertTrue(found.headers().get("set-cookie").get(0).startsWith("zitadel_session_p1=good; "),
                    found.headers().toString());
        } finally {
            h.api().stop(0);
        }
    }

    @Test
    void endsTheSessionOnLogout() throws IOException {
        Hosted h = hosted();
        try {
            assertEquals(303, h.app().send("POST", "/auth/logout", null, null, "cookie", SIGNED_IN,
                    "sec-fetch-site", "same-origin").status());
            assertEquals(302, h.app().send("GET", "/orders", null, null, "cookie", SIGNED_IN,
                    "sec-fetch-site", "same-origin").status());
        } finally {
            h.api().stop(0);
        }
    }

    @Test
    void asksTheServerWhoTheUserIs() throws Exception {
        assertEquals("ada", load("p1").userId().value());
    }

    @Test
    void aSessionOfAnotherProjectIsRefused() {
        ZitadelUserSession found = null;
        try {
            found = load("p2");
        } catch (Exception e) {
            assertInstanceOf(ZitadelAuthException.class, e);
        }
        assertNull(found);
    }
}
