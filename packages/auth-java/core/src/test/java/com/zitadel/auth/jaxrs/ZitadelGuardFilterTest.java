package com.zitadel.auth.jaxrs;

import static org.junit.jupiter.api.Assertions.assertEquals;
import com.zitadel.auth.guard.ZitadelGuard;
import com.zitadel.auth.guard.ZitadelProceed;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import jakarta.ws.rs.GET;
import jakarta.ws.rs.POST;
import jakarta.ws.rs.Path;
import java.net.http.HttpRequest;
import org.glassfish.jersey.server.ResourceConfig;
import org.junit.jupiter.api.Test;

class ZitadelGuardFilterTest {
    @Path("/")
    public static class Pages {
        @GET
        public String home() {
            return "page";
        }

        @POST
        public String echo(String body) {
            return body;
        }
    }

    private static Server server(ZitadelGuard guard) {
        return new Server(new ResourceConfig(Pages.class).register(new ZitadelGuardFilter(guard)));
    }

    @Test
    void refusesACallWithoutAToken() throws Exception {
        var guard = new Fixture().auth.resource(ZitadelResourceUrl.of("https://api.example.com")).guard();
        try (Server server = server(guard)) {
            var answer = server.send(server.to("/"));
            assertEquals(401, answer.statusCode());
            assertEquals(true, answer.headers().firstValue("www-authenticate").isPresent());
        }
    }

    @Test
    void refusesASignedOutCaller() throws Exception {
        try (Server server = server(new Fixture().auth.guards().reject())) {
            assertEquals(401, server.send(server.to("/")).statusCode());
        }
    }

    @Test
    void refusesWithoutADecision() throws Exception {
        try (Server server = server((request, context) -> null)) {
            assertEquals(500, server.send(server.to("/")).statusCode());
        }
    }

    @jakarta.annotation.Priority(1)
    public static final class Earlier implements jakarta.ws.rs.container.ContainerRequestFilter {
        @Override
        public void filter(jakarta.ws.rs.container.ContainerRequestContext context) throws java.io.IOException {
            new ZitadelGuardFilter(passing("bob")).filter(context);
        }
    }

    private static ZitadelGuard passing(String id) {
        return (request, context) -> new ZitadelProceed(new com.zitadel.auth.dialect.ZitadelV4Dialect().principal(
                new com.zitadel.auth.jose.ZitadelClaims(java.util.Map.of("sub", id, "client_id", id)), null), null);
    }

    @Test
    void refusesStackedGuardsThatFindDifferentCallers() throws Exception {
        var config = new ResourceConfig(Pages.class).register(new Earlier())
                .register(new ZitadelGuardFilter(passing("ada")));
        try (Server server = new Server(config)) {
            assertEquals(403, server.send(server.to("/")).statusCode());
        }
    }

    @Test
    void acceptsABearerToken() throws Exception {
        var fixture = new Fixture();
        var guard = fixture.auth.resource(ZitadelResourceUrl.of("https://api.example.com")).guard();
        String token = fixture.issuer.token(new com.zitadel.auth.testkit.ZitadelFakeUser("ada", "acme", java.util.List.of(), java.util.List.of(),
                false), "https://api.example.com");
        try (Server server = server(guard)) {
            assertEquals("page", server.send(server.to("/").header("authorization", "Bearer " + token)).body());
        }
    }

    @Test
    void sendsTheHeadersOfTheGuardAndLeavesTheBody() throws Exception {
        ZitadelGuard guard = (request, context) -> new ZitadelProceed(null, null,
                java.util.Map.of("x-guard", "seen"));
        try (Server server = server(guard)) {
            var answer = server.send(server.to("/").header("content-type", "text/plain")
                    .header("signature-input", "sig=()").POST(HttpRequest.BodyPublishers.ofString("kept")));
            assertEquals("kept", answer.body());
            assertEquals("seen", answer.headers().firstValue("x-guard").orElse(""));
        }
    }
}
