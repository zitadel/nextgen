package com.zitadel.auth.proof;

import com.zitadel.auth.port.ZitadelQuota;
import com.zitadel.auth.port.ZitadelAddOutcome;
import com.zitadel.auth.port.ZitadelCache;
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

    @Test
    void acceptsAValueOnceForEachKind() {
        var guard = new ZitadelReplayGuard(new ZitadelMemoryCache());
        assertTrue(guard.first("a", "v", 60));
        assertFalse(guard.first("a", "v", 60));
        assertTrue(guard.first("b", "v", 60));
    }

    @Test
    void failsClosedWhenTheCacheFails() {
        ZitadelCache cache = new ZitadelCache() {
            @Override
            public String get(String key) {
                return null;
            }

            @Override
            public void put(String key, String value, long lifeSeconds) {
            }

            @Override
            public boolean addIfAbsent(String key, long lifeSeconds) {
                throw new IllegalStateException("down");
            }

            @Override
            public ZitadelAddOutcome addWithinLimit(String key, long lifeSeconds, ZitadelQuota quota) {
                return null;
            }
        };
        var error = assertThrows(ZitadelAuthException.class, () -> new ZitadelReplayGuard(cache).first("a", "v", 60));
        assertEquals(ZitadelErrorCode.STORE_UNAVAILABLE, error.code());
    }

    @Test
    void refusesANewValueOfAnOwnerAtTheLimit() {
        var guard = new ZitadelReplayGuard(new ZitadelMemoryCache());
        var quota = new ZitadelQuota("alice", 1);
        assertTrue(guard.first("jti", "a", 60, quota));
        var error = assertThrows(ZitadelAuthException.class, () -> guard.first("jti", "b", 60, quota));
        assertEquals(ZitadelErrorCode.PROOF_LIMIT_REACHED, error.code());
        assertEquals(429, error.code().httpStatus());
        assertFalse(guard.first("jti", "a", 60, quota));
    }

    @Test
    void failsClosedOnAnAnswerThatItDoesNotKnow() {
        ZitadelCache cache = new ZitadelCache() {
            @Override
            public String get(String key) {
                return null;
            }

            @Override
            public void put(String key, String value, long lifeSeconds) {
            }

            @Override
            public boolean addIfAbsent(String key, long lifeSeconds) {
                return true;
            }

            @Override
            public ZitadelAddOutcome addWithinLimit(String key, long lifeSeconds, ZitadelQuota quota) {
                return null;
            }
        };
        var error = assertThrows(ZitadelAuthException.class,
                () -> new ZitadelReplayGuard(cache).first("jti", "a", 60, new ZitadelQuota("alice", 1)));
        assertEquals(ZitadelErrorCode.STORE_UNAVAILABLE, error.code());
    }
}
