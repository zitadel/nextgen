package com.zitadel.auth.logout;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import java.util.Map;
import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.session.ZitadelMemoryStore;
import com.zitadel.auth.session.ZitadelStoredSession;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import com.zitadel.auth.testkit.ZitadelScriptedTransport;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;

class LogoutTest {
    @Test
    void acceptsTheSharedLogoutTokens() {
        var file = Vectors.file("logout");
        String issuer = Vectors.text(file.get("issuer"));
        var clock = new ZitadelFixedClock(Vectors.number(file.get("now")));
        for (var one : com.zitadel.auth.Vectors.cases("logout", "cases")) {
            Map<String, Object> c = one.map();
            var http = new ZitadelScriptedTransport()
                    .answer(ZitadelHttpResponse.json(200, Json.write(java.util.Map.of("issuer", issuer,
                            "token_endpoint", issuer + "/token", "jwks_uri", issuer + "/keys"))))
                    .answer(ZitadelHttpResponse.json(200, Json.write(file.get("jwks"))));
            var config = ZitadelAuthConfig.builder().issuer(issuer).clientId(Vectors.text(file.get("clientId")))
                    .redirectUrl("https://app.example.com/auth/callback")
                    .secrets("0123456789abcdef0123456789abcdef").lifetime(3600, 86400).build();
            var auth = new ZitadelAuth(config, ZitadelAuthOptions.builder().http(http).clock(clock)
                    .sessionSource(new ZitadelStoredSession(new ZitadelMemoryStore(),
                            new com.zitadel.auth.credential.ZitadelSealer(config.secrets()), config.lifetime(), clock,
                            true))
                    .build());
            var response = auth.logout().backChannel().receive(
                    ZitadelHttpRequest.of("POST", "https://app.example.com/auth/backchannel-logout")
                            .withHeader("content-type", "application/x-www-form-urlencoded")
                            .withBody("logout_token=" + c.get("token")));
            assertEquals(Boolean.TRUE.equals(c.get("accepted")), response.status() == 200,
                    Vectors.text(c.get("name")));
            one.passed();
        }
    }
}
