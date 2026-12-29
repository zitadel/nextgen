package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
class LogoutSpec {
    @Test
    void endsTheSessionInTheApplicationAndAtTheServer() {
        App a = protect(app("zitadel"));
        a.get("/orders");
        var out = a.step("POST", "/auth/logout", "");
        assertTrue(out.header("location").startsWith(Mock.server() + "/zitadel/endsession?"), out.toString());
        assertEquals(302, a.step("GET", "/orders", null).status());
    }

    @Test
    void refusesALogoutByALink() {
        App a = protect(app("zitadel"));
        a.get("/orders");
        assertTrue(a.send("GET", "/auth/logout", a.jar, null).status() >= 400);
        assertEquals("ada", a.get("/orders").body());
    }

    @Test
    void refusesAnAnswerThatNoLogoutOfTheBrowserStarted() {
        App a = protect(app("zitadel"));
        a.get("/orders");
        assertTrue(a.send("GET", "/auth/logout/callback?state=unknown", null, null).status() >= 400);
        assertEquals("ada", a.get("/orders").body());
    }
}
