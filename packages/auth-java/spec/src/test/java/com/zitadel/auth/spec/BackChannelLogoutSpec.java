package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
class BackChannelLogoutSpec {
    private static App receiving() {
        return app("zitadel", ZitadelAuthOptions.builder().sessionSource(stored()));
    }

    /** Asks the mock server for a logout message about the user. */
    private static String logoutToken(App a) {
        var answer = a.send("POST", Mock.server() + "/zitadel/token", null,
                "grant_type=client_credentials&scope=logout&client_id=test-client&client_secret=test-client-secret");
        var found = java.util.regex.Pattern.compile("\"access_token\"\\s*:\\s*\"([^\"]+)\"").matcher(answer.body());
        assertTrue(found.find(), answer.body());
        return found.group(1);
    }

    private static int deliver(App a, String message) {
        return a.send("POST", "/auth/backchannel-logout", null, "logout_token=" + message).status();
    }

    @Test
    void isNotServedWhenSessionsCannotBeFoundByUser() {
        App a = app("zitadel");
        assertEquals(404, deliver(a, logoutToken(a)));
    }

    @Test
    void refusesAMessageThatWasChanged() {
        App a = protect(receiving());
        assertEquals("ada", a.get("/orders").body());
        assertEquals(400, deliver(a, logoutToken(a) + "x"));
        assertEquals(200, a.step("GET", "/orders", null).status());
    }

    @Test
    void refusesAnAccessTokenAsAMessage() {
        App a = receiving();
        assertEquals(400, deliver(a, serviceToken(a.auth).reveal()));
    }

    @Test
    void refusesAMessageThatWasReceivedBefore() {
        App a = receiving();
        String message = logoutToken(a);
        assertEquals(200, deliver(a, message));
        assertEquals(400, deliver(a, message));
    }

    @Test
    void endsTheStoredSession() {
        App a = protect(receiving());
        assertEquals("ada", a.get("/orders").body());
        assertEquals(200, deliver(a, logoutToken(a)));
        assertEquals(302, a.step("GET", "/orders", null).status());
    }
}
