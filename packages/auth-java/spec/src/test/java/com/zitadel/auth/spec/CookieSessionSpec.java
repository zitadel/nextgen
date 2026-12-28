package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
class CookieSessionSpec {
    @Test
    void anExpiringTokenIsRenewed() {
        App a = protect(app("short"));
        var first = a.get("/orders");
        var second = a.get("/orders");
        assertEquals("ada", second.body());
        assertNotEquals("", second.header("x-token"));
        assertNotEquals(first.header("x-token"), second.header("x-token"));
    }

    @Test
    void aStoredSessionKeepsTheTokensOnTheServer() {
        App a = protect(app("zitadel", ZitadelAuthOptions.builder().sessionSource(stored())));
        a.get("/orders");
        assertEquals("ada", a.get("/orders").body());
        assertEquals(1, a.jar.size(), a.jar.keySet().toString());
        assertTrue(a.jar.values().iterator().next().length() <= 200);
    }

    @Test
    void aChangedCookieIsNotASession() {
        App a = protect(app("zitadel"));
        a.get("/orders");
        a.jar.replaceAll((name, value) -> "x" + value);
        assertEquals(302, a.send("GET", "/orders", a.jar, null).status());
    }

    @Test
    void anIdleSessionEnds() {
        var clock = new MovableClock();
        App a = protect(app("zitadel", ZitadelAuthOptions.builder().clock(clock)));
        a.get("/orders");
        clock.advance(48 * 3600);
        assertEquals(302, a.send("GET", "/orders", a.jar, null).status());
    }
}
