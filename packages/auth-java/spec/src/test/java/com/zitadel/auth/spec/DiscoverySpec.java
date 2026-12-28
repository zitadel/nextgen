package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.config.ZitadelAuthConfig;

class DiscoverySpec {
    @Test
    void theServerIsDiscovered() {
        assertEquals(Mock.server() + "/zitadel/token", app("zitadel").auth.metadata().tokenEndpoint());
    }

    @Test
    void aServerThatDoesNotAnswerIsNotReady() {
        var auth = new ZitadelAuth(ZitadelAuthConfig.builder().issuer("http://127.0.0.1:1").clientId("test-client")
                .build());
        var error = assertThrows(ZitadelAuthException.class, auth::ready);
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code());
    }
}
