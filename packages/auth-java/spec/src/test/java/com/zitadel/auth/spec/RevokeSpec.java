package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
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
    void tellsTheServerToDropTheToken() {
        var faults = new Faults();
        var auth = app("zitadel", ZitadelAuthOptions.builder().http(faults)).auth;
        var token = serviceToken(auth);
        int before = faults.calls.get();
        auth.tokens().revoke(token);
        assertEquals(before + 1, faults.calls.get());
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
