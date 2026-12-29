package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.credential.ZitadelSignedCredential;

class SignedCredentialSpec {
    @Test
    void getsATokenWithoutAClientSecret() {
        var source = app("zitadel").auth.tokens().service(null, API, null, new ZitadelSignedCredential(signer()));
        assertNotNull(source.token());
    }

    @Test
    void passesOnTheRefusalOfTheServer() {
        var faults = new Faults();
        faults.refuse = true;
        faults.code = "invalid_client";
        var source = app("zitadel", ZitadelAuthOptions.builder().http(faults)).auth.tokens()
                .service(null, API, null, new ZitadelSignedCredential(signer()));
        var error = assertThrows(ZitadelAuthException.class, source::token);
        assertTrue(error.code() == ZitadelErrorCode.SERVER_REFUSED || error.code() == ZitadelErrorCode.RENEWAL_REFUSED,
                error.code().wire());
        assertEquals("invalid_client", error.serverError());
    }
}
