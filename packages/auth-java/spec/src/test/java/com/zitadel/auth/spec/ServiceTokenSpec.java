package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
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
    void reusesTheTokenWhileItLasts() {
        var auth = app("zitadel").auth;
        assertEquals(serviceToken(auth).reveal(), serviceToken(auth).reveal());
    }

    @Test
    void failsWhenTheServerCannotBeReached() {
        var faults = new Faults();
        var auth = app("zitadel", ZitadelAuthOptions.builder().http(faults)).auth;
        faults.down = true;
        var error = assertThrows(ZitadelAuthException.class, () -> serviceToken(auth));
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code());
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
