package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.auth.ZitadelAuthOptions;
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
    void aLoginThatIsWeakerThanAskedIsRefused() {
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
}
