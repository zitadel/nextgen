package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.resource.ZitadelRemoteVerifier;

class ApiIntrospectSpec {
    @Test
    void anApiAsksTheServerAboutAToken() {
        var auth = app("zitadel").auth;
        var verifier = new ZitadelRemoteVerifier(auth.tokenClient(), 0, auth.dialect());
        var expected = auth.resource(API).expectation();
        assertNotNull(verifier.verify(serviceToken(auth), expected));
        var error = assertThrows(ZitadelAuthException.class,
                () -> verifier.verify(ZitadelAccessToken.of("not-a-token"), expected));
        assertEquals(ZitadelErrorCode.TOKEN_INVALID, error.code());
    }

    @Test
    void anApiCannotAskAServerThatIsDown() {
        var faults = new Faults();
        var auth = app("zitadel", ZitadelAuthOptions.builder().http(faults)).auth;
        var verifier = new ZitadelRemoteVerifier(auth.tokenClient(), 0, auth.dialect());
        var token = serviceToken(auth);
        faults.down = true;
        var error = assertThrows(ZitadelAuthException.class,
                () -> verifier.verify(token, auth.resource(API).expectation()));
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code());
    }

    @Test
    void anApiRefusesAnActiveTokenOfAnotherApi() {
        var auth = app("zitadel").auth;
        var verifier = new ZitadelRemoteVerifier(auth.tokenClient(), 0, auth.dialect());
        var error = assertThrows(ZitadelAuthException.class,
                () -> verifier.verify(serviceToken(auth), auth.resource(BILLING).expectation()));
        assertEquals(ZitadelErrorCode.TOKEN_INVALID, error.code());
    }
}
