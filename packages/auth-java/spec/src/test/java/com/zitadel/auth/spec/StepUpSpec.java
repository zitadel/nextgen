package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.authorize.ZitadelAssurance;
import com.zitadel.auth.login.ZitadelLoginStartOptions;
import com.zitadel.auth.port.ZitadelHttpResponse;

class StepUpSpec {
    @Test
    void aRiskyActionAsksForAStrongerLogin() {
        App a = app("zitadel");
        a.get("/auth/login");
        a.on("/pay", a.auth.guards().stepUp(ZitadelAssurance.withMfa()), whoami(a.auth));
        var found = a.step("GET", "/pay", null);
        assertEquals(302, found.status());
        assertTrue(found.header("location").contains("acr_values=mfa"), found.header("location"));
    }

    @Test
    void refusesAPasswordLoginWhereTwoFactorsAreAsked() {
        App a = app("zitadel");
        a.on("/start", (request, context) -> {
            var started = a.auth.login().start(request,
                    ZitadelLoginStartOptions.builder().assurance(ZitadelAssurance.withMfa()).build());
            var out = ZitadelHttpResponse.redirect(started.location());
            for (String cookie : started.cookies()) {
                out = out.addHeader("set-cookie", cookie);
            }
            return out;
        });
        assertTrue(a.get("/start").status() >= 400);
    }

    @Test
    void letsAFreshEnoughLoginIn() {
        App a = app("zitadel");
        a.on("/safe", a.auth.guards().stepUp(new ZitadelAssurance(false, 600L, null)), whoami(a.auth));
        assertEquals(200, a.get("/safe").status());
    }

    @Test
    void sendsALoginThatIsTooOldToTheLoginPage() {
        var clock = new MovableClock();
        App a = app("zitadel", ZitadelAuthOptions.builder().clock(clock));
        a.on("/safe", a.auth.guards().stepUp(new ZitadelAssurance(false, 60L, null)), whoami(a.auth));
        a.on("/", a.auth.guards().login(), whoami(a.auth));
        a.get("/");
        clock.advance(180);
        var found = a.step("GET", "/safe", null);
        assertTrue(found.header("location").contains("max_age=60"), found.header("location"));
    }

    @Test
    void asksAnApiCallerForAStrongerLogin() {
        App a = app("zitadel");
        a.on("/api", a.auth.guards().stepUp(ZitadelAssurance.withMfa(), a.auth.resource(API).guard()),
                (request, context) -> ZitadelHttpResponse.of(204));
        var found = a.send("GET", "/api", null, null, "authorization", "Bearer " + serviceToken(a.auth).reveal());
        assertTrue(found.header("www-authenticate").contains("insufficient_user_authentication"),
                found.header("www-authenticate"));
    }
}
