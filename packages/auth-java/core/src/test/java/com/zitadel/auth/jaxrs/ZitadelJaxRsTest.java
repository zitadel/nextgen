package com.zitadel.auth.jaxrs;

import static org.junit.jupiter.api.Assertions.assertEquals;
import com.zitadel.auth.port.ZitadelHttpResponse;
import jakarta.ws.rs.GET;
import jakarta.ws.rs.Path;
import org.glassfish.jersey.server.ResourceConfig;
import org.junit.jupiter.api.Test;

class ZitadelJaxRsTest {
    @Path("/")
    public static class Pages {
        @GET
        public jakarta.ws.rs.core.Response get() {
            return ZitadelJaxRs.response(ZitadelHttpResponse.json(201, "{}").addHeader("set-cookie", "a=1")
                    .addHeader("set-cookie", "b=2"));
        }
    }

    @Test
    void writesTheWholeResponse() throws Exception {
        try (Server server = new Server(new ResourceConfig(Pages.class))) {
            var answer = server.send(server.to("/"));
            assertEquals(201, answer.statusCode());
            assertEquals("{}", answer.body());
            assertEquals(2, answer.headers().allValues("set-cookie").size());
        }
    }
}
