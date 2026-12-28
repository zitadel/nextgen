package com.zitadel.auth.jaxrs;

import static org.junit.jupiter.api.Assertions.assertEquals;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import com.zitadel.auth.webhook.ZitadelWebhookVerifier;
import jakarta.ws.rs.POST;
import jakarta.ws.rs.Path;
import java.net.http.HttpRequest;
import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.util.HexFormat;
import javax.crypto.Mac;
import javax.crypto.spec.SecretKeySpec;
import org.glassfish.jersey.server.ResourceConfig;
import org.junit.jupiter.api.Test;

class ZitadelWebhookFilterTest {
    @Path("/")
    public static class Hook {
        @POST
        public String receive(String body) {
            return body;
        }
    }

    private static Server server() {
        var verifier = new ZitadelWebhookVerifier(ZitadelSecret.of("signing"), new ZitadelFixedClock(1000));
        return new Server(new ResourceConfig(Hook.class).register(new ZitadelWebhookFilter(verifier)));
    }

    private static String signature(String body) throws GeneralSecurityException {
        Mac mac = Mac.getInstance("HmacSHA256");
        mac.init(new SecretKeySpec("signing".getBytes(StandardCharsets.UTF_8), "HmacSHA256"));
        return "t=1000,v1=" + HexFormat.of().formatHex(mac.doFinal(("1000." + body).getBytes(StandardCharsets.UTF_8)));
    }

    @Test
    void givesTheResourceTheVerifiedBody() throws Exception {
        try (Server server = server()) {
            var post = server.to("/").header("content-type", "application/json")
                    .header("zitadel-signature", signature("{}")).POST(HttpRequest.BodyPublishers.ofString("{}"));
            assertEquals("{}", server.send(post).body());
        }
    }

    @Test
    void refusesAWrongSignature() throws Exception {
        try (Server server = server()) {
            var post = server.to("/").header("content-type", "application/json")
                    .header("zitadel-signature", signature("{}")).POST(HttpRequest.BodyPublishers.ofString("[]"));
            var answer = server.send(post);
            assertEquals(true, answer.statusCode() >= 400 && answer.statusCode() < 500);
        }
    }
}
