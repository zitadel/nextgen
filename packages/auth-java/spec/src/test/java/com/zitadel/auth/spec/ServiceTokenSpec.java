package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
class ServiceTokenSpec {
    @Test
    void aJobGetsATokenWithoutAUser() {
        var auth = app("zitadel").auth;
        var got = serviceToken(auth);
        assertNotNull(got);
        auth.tokens().revoke(got);
    }

    @Test
    void aJobWithARefusedCredentialGetsNoToken() {
        var faults = new Faults();
        faults.refuse = true;
        var auth = app("zitadel", ZitadelAuthOptions.builder().http(faults)).auth;
        var error = assertThrows(ZitadelAuthException.class, () -> serviceToken(auth));
        assertTrue(error.code() == ZitadelErrorCode.SERVER_REFUSED || error.code() == ZitadelErrorCode.RENEWAL_REFUSED,
                error.code().wire());
    }
}
