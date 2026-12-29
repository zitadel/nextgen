package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.jose.ZitadelKeyFileSigner;
import java.util.List;

class AssertionTokenSpec {
    @Test
    void getsATokenWithASignedAssertion() {
        var source = app("zitadel").auth.tokens().assertion("robot", signer(), List.of(ZitadelScope.of("openid")),
                API, null);
        assertNotNull(source.token());
    }

    @Test
    void passesOnTheRefusalOfTheServer() {
        var faults = new Faults();
        faults.refuse = true;
        var source = app("zitadel", ZitadelAuthOptions.builder().http(faults)).auth.tokens()
                .assertion("robot", signer(), List.of(ZitadelScope.of("openid")), API, null);
        var error = assertThrows(ZitadelAuthException.class, source::token);
        assertEquals(ZitadelErrorCode.SERVER_REFUSED, error.code());
        assertEquals("invalid_grant", error.serverError());
    }

    @Test
    void refusesAFileThatIsNotAKey() {
        var error = assertThrows(ZitadelAuthException.class,
                () -> ZitadelKeyFileSigner.of("{\"type\":\"serviceaccount\"}"));
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
    }
}
