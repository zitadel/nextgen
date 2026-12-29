package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.config.ZitadelAuthConfig;

class DiscoverySpec {
    @Test
    void findsTheEndpointsOfTheServer() {
        assertEquals(Mock.server() + "/zitadel/token", app("zitadel").auth.metadata().tokenEndpoint());
    }

    @Test
    void readsTheDocumentOnce() {
        var faults = new Faults();
        var auth = app("zitadel", ZitadelAuthOptions.builder().http(faults)).auth;
        int before = faults.calls.get();
        auth.metadata();
        auth.metadata();
        assertEquals(before + 1, faults.calls.get());
    }

    @Test
    void readsTheDocumentAgainAfterAnOutage() {
        var faults = new Faults();
        var auth = app("zitadel", ZitadelAuthOptions.builder().http(faults)).auth;
        faults.down = true;
        var error = assertThrows(ZitadelAuthException.class, auth::metadata);
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code());
        faults.down = false;
        assertEquals(Mock.server() + "/zitadel/token", auth.metadata().tokenEndpoint());
    }

    @Test
    void failsEarlyForAnAddressWithoutAServer() {
        var auth = new ZitadelAuth(ZitadelAuthConfig.builder().issuer("http://127.0.0.1:1").clientId("test-client")
                .build());
        var error = assertThrows(ZitadelAuthException.class, auth::ready);
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code());
        assertTrue(error.temporary());
    }
}
