package com.zitadel.auth.credential;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.failure.ZitadelAuthException;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Test;

class TokenTest {
    @Test
    void secretsNeverPrint() {
        var token = ZitadelAccessToken.of("topsecret");
        record Wrapper(ZitadelAccessToken token) {
        }
        for (var out : List.of(token.toString(), String.valueOf(new Wrapper(token)), String.format("%s %s", token,
                new Wrapper(token)))) {
            assertFalse(out.contains("topsecret"), out);
        }
        assertEquals("topsecret", token.reveal());
    }

    @Test
    void emptyValuesAreRefused() {
        assertThrows(ZitadelAuthException.class, () -> ZitadelSecret.of(""));
        assertThrows(ZitadelAuthException.class, () -> ZitadelRefreshToken.of(""));
        assertThrows(ZitadelAuthException.class, () -> ZitadelIdToken.of(""));
    }
}
