package com.zitadel.auth.proof;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.port.ZitadelMemoryCache;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import org.junit.jupiter.api.Test;

class ReplayTest {
    @Test
    void replayGuard() {
        var guard = new ZitadelReplayGuard(new ZitadelMemoryCache(1, new ZitadelFixedClock(0)));
        assertTrue(guard.first("jti", "a", 60));
        assertFalse(guard.first("jti", "a", 60));
        var error = assertThrows(ZitadelAuthException.class, () -> guard.first("jti", "b", 60));
        assertEquals(ZitadelErrorCode.STORE_UNAVAILABLE, error.code());
    }
}
