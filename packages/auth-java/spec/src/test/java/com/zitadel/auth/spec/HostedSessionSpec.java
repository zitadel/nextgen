package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.sun.net.httpserver.HttpServer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelJdkHttp;
import com.zitadel.auth.session.ZitadelHostedSession;
import com.zitadel.auth.session.ZitadelUserSession;
import java.net.InetSocketAddress;

/** The session server of the next generation is not in the mock server, so a small server stands for it. */
class HostedSessionSpec {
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
    void aSessionThatTheServerHoldsIsRead() throws Exception {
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
