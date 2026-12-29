package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
class ServiceTokenSpec {
    @Test
    void getsATokenWithoutAUserAndCanRevokeIt() {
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
    void getsANewTokenBeforeTheOldOneExpires() {
        var clock = new MovableClock();
        var auth = app("zitadel", ZitadelAuthOptions.builder().clock(clock)).auth;
        var first = serviceToken(auth);
        clock.advance(3580);
        assertNotEquals(first.reveal(), serviceToken(auth).reveal());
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
    void passesOnTheRefusalOfAClientThatProvesNothing() {
        var faults = new Faults();
        faults.refuse = true;
        faults.code = "invalid_client";
        var auth = app("zitadel", ZitadelAuthOptions.builder().http(faults)).auth;
        var error = assertThrows(ZitadelAuthException.class, () -> serviceToken(auth));
        assertTrue(error.code() == ZitadelErrorCode.SERVER_REFUSED || error.code() == ZitadelErrorCode.RENEWAL_REFUSED,
                error.code().wire());
        assertEquals("invalid_client", error.serverError());
    }
}
