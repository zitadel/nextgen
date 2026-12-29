package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.port.ZitadelHttpResponse;

class ApiLocalSpec {
    @Test
    void anApiRefusesTheTokenOfAnotherApi() {
        var auth = app("zitadel").auth;
        var token = serviceToken(auth);
        var expected = auth.resource(ZitadelResourceUrl.of("https://billing.example.com")).expectation();
        var error = assertThrows(ZitadelAuthException.class, () -> auth.tokenVerifier().verify(token, expected));
        assertEquals(ZitadelErrorCode.TOKEN_INVALID, error.code());
    }

    @Test
    void anApiRefusesAChangedToken() {
        var auth = app("zitadel").auth;
        var changed = ZitadelAccessToken.of(serviceToken(auth).reveal() + "x");
        var expected = auth.resource(API).expectation();
        var error = assertThrows(ZitadelAuthException.class, () -> auth.tokenVerifier().verify(changed, expected));
        assertEquals(ZitadelErrorCode.TOKEN_INVALID, error.code());
    }

    @Test
    void anApiAcceptsTheTokenOfThisApi() {
        var auth = app("zitadel").auth;
        assertNotNull(auth.tokenVerifier().verify(serviceToken(auth), auth.resource(API).expectation()));
    }

    @Test
    void anApiAcceptsAnUnchangedToken() {
        var a = protect(app("zitadel"));
        a.on("/api", a.auth.resource(API).guard(), (request, context) -> ZitadelHttpResponse.of(204));
        var token = a.get("/orders").header("x-token");
        assertEquals(204, a.send("GET", "/api", null, null, "authorization", "Bearer " + token).status());
    }

    @Test
    void anApiRefusesAnExpiredToken() {
        var clock = new MovableClock();
        var auth = app("zitadel", ZitadelAuthOptions.builder().clock(clock)).auth;
        var token = serviceToken(auth);
        clock.advance(86_400);
        var error = assertThrows(ZitadelAuthException.class,
                () -> auth.tokenVerifier().verify(token, auth.resource(API).expectation()));
        assertEquals(ZitadelErrorCode.TOKEN_EXPIRED, error.code());
    }

    @Test
    void anApiRefusesATokenInTheAddress() {
        var a = protect(app("zitadel"));
        a.on("/api", a.auth.resource(API).guard(), (request, context) -> ZitadelHttpResponse.of(204));
        var token = a.get("/orders").header("x-token");
        assertTrue(a.send("GET", "/api?access_token=" + token, null, null).status() >= 400);
    }
}
