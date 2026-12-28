package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.jose.ZitadelKeyFileSigner;
import java.util.List;

class AssertionTokenSpec {
    @Test
    void aMachineKeyGetsAToken() {
        var source = app("zitadel").auth.tokens().assertion("robot", signer(), List.of(ZitadelScope.of("openid")),
                API, null);
        assertNotNull(source.token());
    }

    @Test
    void aFileThatIsNotAKeyIsRefused() {
        var error = assertThrows(ZitadelAuthException.class,
                () -> new ZitadelKeyFileSigner("{\"type\":\"serviceaccount\"}"));
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
    }
}
