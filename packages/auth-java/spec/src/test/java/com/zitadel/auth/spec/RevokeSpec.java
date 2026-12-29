package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.logout.ZitadelLogoutStartOptions;
import com.zitadel.auth.port.ZitadelHttpResponse;
class RevokeSpec {
    @Test
    void aJobRevokesItsToken() {
        var auth = app("zitadel").auth;
        auth.tokens().revoke(serviceToken(auth));
    }

    @Test
    void tellsTheServerToDropTheToken() {
        var faults = new Faults();
        var auth = app("zitadel", ZitadelAuthOptions.builder().http(faults)).auth;
        var token = serviceToken(auth);
        int before = faults.calls.get();
        auth.tokens().revoke(token);
        assertEquals(before + 1, faults.calls.get());
    }

    @Test
    void aTokenThatCannotBeRevokedIsReported() {
        var faults = new Faults();
        var auth = app("zitadel", ZitadelAuthOptions.builder().http(faults)).auth;
        var token = serviceToken(auth);
        faults.down = true;
        var error = assertThrows(ZitadelAuthException.class, () -> auth.tokens().revoke(token));
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code());
    }

    private static void logOut(App a) {
        a.on("/bye", (request, context) -> {
            var started = a.auth.logout().start(request, new ZitadelLogoutStartOptions(null, true));
            var out = ZitadelHttpResponse.redirect(started.location());
            for (String cookie : started.cookies()) {
                out = out.addHeader("set-cookie", cookie);
            }
            return out;
        });
        a.step("GET", "/bye", null);
    }

    @Test
    void revokesTheRefreshTokenOfTheSession() {
        var faults = new Faults();
        App a = protect(app("zitadel", ZitadelAuthOptions.builder().http(faults)));
        a.get("/orders");
        logOut(a);
        assertTrue(faults.revocations.get() > 0);
    }

    @Test
    void revokesTheTokensAtTheLogoutRoute() {
        var faults = new Faults();
        App a = protect(app("zitadel", ZitadelAuthOptions.builder().http(faults)));
        a.get("/orders");
        a.step("POST", "/auth/logout", "");
        assertTrue(faults.revocations.get() > 0);
    }

    @Test
    void endsTheSessionAlthoughTheTokenCouldNotBeRevoked() {
        var faults = new Faults();
        App a = protect(app("zitadel", ZitadelAuthOptions.builder().http(faults)));
        a.get("/orders");
        faults.revokeStatus = 503;
        logOut(a);
        assertEquals(302, a.step("GET", "/orders", null).status());
    }

    @Test
    void failsWhenTheServerRefusesToRevoke() {
        var faults = new Faults();
        var auth = app("zitadel", ZitadelAuthOptions.builder().http(faults)).auth;
        var token = serviceToken(auth);
        faults.revokeStatus = 400;
        var error = assertThrows(ZitadelAuthException.class, () -> auth.tokens().revoke(token));
        assertEquals(ZitadelErrorCode.SERVER_REFUSED, error.code());
    }
}
