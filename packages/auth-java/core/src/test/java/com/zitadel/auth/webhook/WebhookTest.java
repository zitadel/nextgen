package com.zitadel.auth.webhook;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import java.util.Map;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.testkit.ZitadelFixedClock;

class WebhookTest {
    @Test
    void verifiesTheSharedDeliveries() {
        var file = Vectors.file("webhook");
        var verifier = new ZitadelWebhookVerifier(ZitadelSecret.of(Vectors.text(file.get("secret"))),
                new ZitadelFixedClock(Vectors.number(file.get("now"))));
        for (var one : com.zitadel.auth.Vectors.cases("webhook", "cases")) {
            Map<String, Object> c = one.map();
            var request = Vectors.request("POST", "https://app.example.com/hook", java.util.Map.of())
                    .withBody(Vectors.text(c.get("body")));
            if (c.get("header") != null) {
                request = request.withHeader(Vectors.text(file.get("headerName")), Vectors.text(c.get("header")));
            }
            var sent = request;
            if (Boolean.TRUE.equals(c.get("valid"))) {
                assertArrayEquals(sent.body(), verifier.verify(sent), Vectors.text(c.get("name")));
            } else {
                assertThrows(ZitadelAuthException.class, () -> verifier.verify(sent), Vectors.text(c.get("name")));
            }
            one.passed();
        }
    }
}
