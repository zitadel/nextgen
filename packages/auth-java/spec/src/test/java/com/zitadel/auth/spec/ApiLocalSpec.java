package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.identifier.ZitadelResourceUrl;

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
}
