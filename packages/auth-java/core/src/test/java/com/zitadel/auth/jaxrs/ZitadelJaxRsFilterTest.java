package com.zitadel.auth.jaxrs;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;
import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.port.ZitadelHttpResponse;
import java.net.URI;
import java.util.Map;
import java.util.stream.Collectors;
import jakarta.ws.rs.GET;
import jakarta.ws.rs.POST;
import jakarta.ws.rs.Path;
import jakarta.ws.rs.core.Context;
import jakarta.ws.rs.core.SecurityContext;
import java.net.http.HttpRequest;
import org.glassfish.jersey.server.ResourceConfig;
import org.junit.jupiter.api.Test;

class ZitadelJaxRsFilterTest {
    @Path("/")
    public static class Pages {
        @GET
        public String home(@Context SecurityContext security) {
            return ZitadelJaxRs.principal(security).isPresent() ? "in" : "out";
        }

        @POST
        public String echo(String body) {
            return body;
        }
    }

    private static Server server() {
        return new Server(new ResourceConfig(Pages.class).register(new ZitadelJaxRsFilter(new Fixture().auth)));
    }

    @Test
    void answersTheLoginRoute() throws Exception {
        try (Server server = server()) {
            var answer = server.send(server.to("/auth/login"));
            assertEquals(302, answer.statusCode());
            assertTrue(answer.headers().firstValue("location").orElse("").startsWith("https://id.example.com/"));
            assertTrue(answer.headers().firstValue("set-cookie").isPresent());
        }
    }

    @Test
    void signsInAtTheCallbackAndShowsTheCallerToTheResource() throws Exception {
        Fixture fixture = new Fixture();
        try (Server server = new Server(new ResourceConfig(Pages.class)
                .register(new ZitadelJaxRsFilter(fixture.auth)))) {
            var start = server.send(server.to("/auth/login"));
            var sent = Params.parse(URI.create(start.headers().firstValue("location").orElseThrow()).getRawQuery());
            fixture.issuer.answer("/token", 200, Json.write(Map.of("access_token", "opaque", "token_type", "Bearer",
                    "expires_in", 60, "id_token",
                    fixture.issuer.sign(Map.of("aud", "app", "sid", "session-1", "nonce", sent.get("nonce"))))));
            var done = server.send(server.to("/auth/callback?code=c&state=" + sent.get("state"))
                    .header("cookie", start.headers().firstValue("set-cookie").orElseThrow().split(";")[0]));
            assertEquals(303, done.statusCode());
            String cookies = done.headers().allValues("set-cookie").stream().map(c -> c.split(";")[0])
                    .collect(Collectors.joining("; "));
            assertEquals("in", server.send(server.to("/").header("cookie", cookies)).body());
        }
    }

    @Test
    void refusesAnOwnRouteBodyOverTheLimit() throws Exception {
        try (Server server = server()) {
            var post = server.to("/auth/logout").POST(HttpRequest.BodyPublishers.ofByteArray(new byte[(1 << 20) + 1]));
            assertEquals(413, server.send(post).statusCode());
        }
    }

    @Test
    void givesALogoutReceiverItsBody() throws Exception {
        ZitadelAuth auth = new Fixture(options -> options.logoutReceivers(Map.of("backchannel-logout",
                request -> ZitadelHttpResponse.of(200, request.text())))).auth;
        try (Server server = new Server(new ResourceConfig(Pages.class).register(new ZitadelJaxRsFilter(auth)))) {
            var post = server.to("/auth/backchannel-logout").POST(HttpRequest.BodyPublishers.ofString("token"));
            assertEquals("token", server.send(post).body());
        }
    }

    @Test
    void letsASignedOutCallerThrough() throws Exception {
        try (Server server = server()) {
            assertEquals("out", server.send(server.to("/")).body());
        }
    }

    @Test
    void leavesTheBodyToTheApplication() throws Exception {
        try (Server server = server()) {
            var post = server.to("/").header("content-type", "text/plain")
                    .POST(HttpRequest.BodyPublishers.ofString("kept"));
            assertEquals("kept", server.send(post).body());
        }
    }

    @Test
    void refusesACrossSiteLogout() throws Exception {
        try (Server server = server()) {
            var post = server.to("/auth/logout").header("origin", "https://other.example.com")
                    .POST(HttpRequest.BodyPublishers.noBody());
            assertEquals(403, server.send(post).statusCode());
        }
    }

    @Test
    void logsOutOnPost() throws Exception {
        Fixture fixture = new Fixture();
        try (Server server = new Server(new ResourceConfig(Pages.class)
                .register(new ZitadelJaxRsFilter(fixture.auth)))) {
            var start = server.send(server.to("/auth/login"));
            var sent = Params.parse(URI.create(start.headers().firstValue("location").orElseThrow()).getRawQuery());
            fixture.issuer.answer("/token", 200, Json.write(Map.of("access_token", "opaque", "token_type", "Bearer",
                    "expires_in", 60, "id_token",
                    fixture.issuer.sign(Map.of("aud", "app", "sid", "session-1", "nonce", sent.get("nonce"))))));
            var done = server.send(server.to("/auth/callback?code=c&state=" + sent.get("state"))
                    .header("cookie", start.headers().firstValue("set-cookie").orElseThrow().split(";")[0]));
            String cookies = done.headers().allValues("set-cookie").stream().map(c -> c.split(";")[0])
                    .collect(Collectors.joining("; "));
            var out = server.send(server.to("/auth/logout").header("cookie", cookies)
                    .POST(HttpRequest.BodyPublishers.noBody()));
            assertEquals(303, out.statusCode());
            assertTrue(!out.headers().allValues("set-cookie").isEmpty());
        }
    }
}
