package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
class LogoutSpec {
    @Test
    void logoutEndsTheSessionInTheApplicationAndAtTheServer() {
        App a = protect(app("zitadel"));
        a.get("/orders");
        var out = a.step("POST", "/auth/logout", "");
        assertTrue(out.header("location").startsWith(Mock.server() + "/zitadel/endsession?"), out.toString());
        assertEquals(302, a.step("GET", "/orders", null).status());
    }

    @Test
    void aLogoutByALinkOrAStrangeReturnIsRefused() {
        App a = protect(app("zitadel"));
        a.get("/orders");
        for (String path : new String[] {"/auth/logout", "/auth/logout/callback?state=unknown"}) {
            assertTrue(a.send("GET", path, a.jar, null).status() >= 400, path);
        }
        assertEquals("ada", a.get("/orders").body());
    }
}
