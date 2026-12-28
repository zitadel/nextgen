package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
class OwnTransportSpec {
    @Test
    void everyCallUsesTheTransportOfTheApplication() {
        var counting = new Faults();
        app("zitadel", ZitadelAuthOptions.builder().http(counting)).auth.ready();
        assertTrue(counting.calls.get() > 0);
    }

    @Test
    void aCallThatTheTransportCannotMakeFails() {
        var faults = new Faults();
        faults.down = true;
        var auth = app("zitadel", ZitadelAuthOptions.builder().http(faults)).auth;
        var error = assertThrows(ZitadelAuthException.class, auth::ready);
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code());
    }
}
