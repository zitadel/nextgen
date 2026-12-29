package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import java.util.HashMap;
import java.util.Map;
import org.junit.jupiter.api.Test;

class StoredSessionSpec {
    @Test
    void isGoneAfterLogoutEvenWithTheOldCookie() {
        App a = protect(app("zitadel", ZitadelAuthOptions.builder().sessionSource(stored())));
        a.get("/orders");
        Map<String, String> old = new HashMap<>(a.jar);
        a.step("POST", "/auth/logout", "");
        assertEquals(302, a.send("GET", "/orders", old, null).status());
    }

    @Test
    void answers503AndKeepsTheCookie() {
        Outage store = new Outage();
        App a = protect(app("zitadel", ZitadelAuthOptions.builder().sessionSource(stored(store))));
        a.get("/orders");
        store.down = true;
        assertEquals(503, a.send("GET", "/orders", a.jar, null).status());
        assertFalse(a.jar.isEmpty());
    }

    @Test
    void forgetsASessionThatTheStoreNoLongerHolds() {
        App a = protect(app("zitadel", ZitadelAuthOptions.builder().sessionSource(stored())));
        a.get("/orders");
        App other = protect(app("zitadel", ZitadelAuthOptions.builder().sessionSource(stored())));
        assertEquals(302, other.send("GET", "/orders", a.jar, null).status());
    }
}
