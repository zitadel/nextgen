package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
class RevokeSpec {
    @Test
    void aJobRevokesItsToken() {
        var auth = app("zitadel").auth;
        auth.tokens().revoke(serviceToken(auth));
    }

    @Test
    void aTokenThatCannotBeRevokedIsReported() {
        var faults = new Faults();
        var auth = app("zitadel", ZitadelAuthOptions.builder().http(faults)).auth;
        var token = serviceToken(auth);
        faults.down = true;
        var error = assertThrows(ZitadelAuthException.class, () -> auth.tokens().revoke(token));
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code());
    }
}
