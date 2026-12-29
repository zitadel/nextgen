package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import java.util.Map;
import org.junit.jupiter.api.Test;
class CookieRenewalSpec {
    @Test
    void writesTheRenewedTokensBackToTheCookie() {
        App a = protect(app("short"));
        a.get("/orders");
        var before = Map.copyOf(a.jar);
        var found = a.get("/orders");
        assertEquals("ada", found.body());
        assertFalse(found.headers().getOrDefault("set-cookie", java.util.List.of()).isEmpty());
        assertNotEquals(before, a.jar);
    }

    @Test
    void theUserStaysLoggedInAfterTheAccessTokenExpired() {
        var clock = new MovableClock();
        App a = protect(app("short", ZitadelAuthOptions.builder().clock(clock)));
        a.get("/orders");
        clock.advance(25);
        var found = a.get("/orders");
        assertEquals(200, found.status());
        assertEquals("ada", found.body());
    }
}
