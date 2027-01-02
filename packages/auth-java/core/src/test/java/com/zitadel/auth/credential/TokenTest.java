package com.zitadel.auth.credential;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.failure.ZitadelAuthException;
import java.util.List;
import org.junit.jupiter.api.Test;

class TokenTest {
    @Test
    void hidesTheValueOnEveryPath() {
        record Wrapper(Object value) {
        }
        for (var value : List.of(ZitadelSecret.of("s3cret"), ZitadelAccessToken.of("s3cret"))) {
            for (var out : List.of(value.toString(), String.valueOf(new Wrapper(value)),
                    String.format("%s %s", value, new Wrapper(value)))) {
                assertFalse(out.contains("s3cret"), out);
            }
            assertEquals("s3cret", value.reveal());
        }
    }

    @Test
    void refusesAnEmptyValue() {
        var error = assertThrows(ZitadelAuthException.class, () -> ZitadelSecret.of(""));
        assertEquals("secret", error.field());
    }

    @Test
    void refusesEmptyTokens() {
        assertThrows(ZitadelAuthException.class, () -> ZitadelAccessToken.of(""));
        assertThrows(ZitadelAuthException.class, () -> ZitadelRefreshToken.of(""));
        assertThrows(ZitadelAuthException.class, () -> ZitadelIdToken.of(""));
    }
}
