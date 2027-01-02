package com.zitadel.auth.jaxrs;

import static org.junit.jupiter.api.Assertions.assertEquals;
import jakarta.ws.rs.GET;
import jakarta.ws.rs.Path;
import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;
import org.glassfish.jersey.server.ResourceConfig;
import org.junit.jupiter.api.Test;

class ZitadelGuardFeatureTest {
    @Retention(RetentionPolicy.RUNTIME)
    @interface SignedIn {
    }

    @Path("/")
    public static class Pages {
        @GET
        public String open() {
            return "open";
        }

        @GET
        @Path("closed")
        @SignedIn
        public String closed() {
            return "closed";
        }
    }

    interface Guarded {
        @GET
        @Path("closed")
        @SignedIn
        String closed();
    }

    @Path("/inherited")
    public static class Inherits implements Guarded {
        @Override
        public String closed() {
            return "closed";
        }
    }

    @Test
    void protectsAMethodThatInheritsTheAnnotationFromAnInterface() throws Exception {
        var feature = new ZitadelGuardFeature().guard(SignedIn.class, new Fixture().auth.guards().reject());
        try (Server server = new Server(new ResourceConfig(Inherits.class).register(feature))) {
            assertEquals(401, server.send(server.to("/inherited/closed")).statusCode());
        }
    }

    @Test
    void protectsOnlyTheAnnotatedMethod() throws Exception {
        var feature = new ZitadelGuardFeature().guard(SignedIn.class, new Fixture().auth.guards().reject());
        try (Server server = new Server(new ResourceConfig(Pages.class).register(feature))) {
            assertEquals("open", server.send(server.to("/")).body());
            assertEquals(401, server.send(server.to("/closed")).statusCode());
        }
    }
}
