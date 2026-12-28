package com.zitadel.auth.testkit;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.jose.ZitadelJwt;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import java.net.URI;
import java.time.Duration;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;

class IssuerTest {
    private final ZitadelFixedClock clock = new ZitadelFixedClock(1_800_000_000L);
    private final ZitadelFakeIssuer issuer = new ZitadelFakeIssuer("https://issuer.example.com", clock);

    private ZitadelHttpResponse send(ZitadelHttpRequest request) {
        return issuer.send(request, Duration.ofSeconds(1));
    }

    private ZitadelHttpResponse post(String path, Params form) {
        return send(ZitadelHttpRequest.of("POST", issuer.issuer() + path).withBody(form.toString()));
    }

    private ZitadelHttpResponse authorize(String redirect) {
        return send(ZitadelHttpRequest.get(issuer.issuer() + "/authorize?"
                + Params.of("client_id", issuer.clientId(), "redirect_uri", redirect, "state", "s")));
    }

    @Test
    void fakeIssuerSignsTokens() {
        var tokens = Map.of(
                issuer.token(ZitadelFakeUser.named("ada"), "a"), "ada",
                issuer.serviceToken("job", "https://api.example.com"), "job",
                issuer.logoutToken("eve", "sid"), "eve");
        tokens.forEach((token, subject) -> {
            var claims = ZitadelJwt.peek(token);
            assertEquals(subject, claims.text("sub"));
            assertEquals(issuer.issuer(), claims.text("iss"));
        });
        assertNull(ZitadelJwt.peek(issuer.logoutToken(null, "sid")).get("sub"));
        assertEquals(404, send(ZitadelHttpRequest.get(issuer.issuer() + "/nothing")).status());
        var service = post("/token", Params.of("grant_type", "client_credentials"));
        assertEquals(300L, Json.object(service.text()).get("expires_in"));
        issuer.logIn(ZitadelFakeUser.named("grace").withMfa());
        var login = Json.object(post("/token", Params.of("grant_type", "authorization_code")).text());
        var identity = ZitadelJwt.peek((String) login.get("id_token"));
        assertEquals("grace", identity.text("sub"));
        assertEquals(List.of("mfa"), identity.texts("amr"));
    }

    @Test
    void transportAndIssuer() {
        post("/revoke", Params.of("token", "one"));
        assertEquals(List.of("one"), issuer.revoked());
        var back = URI.create(authorize("https://app.example.com/cb").header("location"));
        var query = Params.parse(back.getRawQuery());
        assertEquals("s", query.get("state"));
        assertNotNull(query.get("code"));
        assertEquals(false,
                Json.object(post("/introspect", Params.of("token", "nonsense")).text()).get("active"));
        assertEquals(true, Json.object(post("/introspect", Params.of("token", issuer.sign(Map.of()))).text())
                .get("active"));
        assertEquals(3 + 1, issuer.requests().size());
    }

    @ParameterizedTest
    @CsvSource({
        "https://app.example.com/auth/callback,302",
        "http://localhost:3000/auth/callback,302",
        "http://evil.example.com/,400",
        "//evil.example.com,400",
        "javascript:alert(1),400",
        "https://a@app.example.com/,400",
        "https://app.example.com/#x,400",
        "/relative,400"
    })
    void theFakeLoginRedirectsOnlyToSafeAddresses(String redirect, int status) {
        assertEquals(status, authorize(redirect).status());
    }
}
