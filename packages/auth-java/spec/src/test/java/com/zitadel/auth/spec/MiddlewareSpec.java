package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.guard.ZitadelProceed;
import com.zitadel.auth.port.ZitadelHttpResponse;

class MiddlewareSpec {
    private static App who() {
        App a = app("zitadel");
        return a.on("/who", (request, context) -> {
            var opened = a.auth.middleware().open(request);
            return ZitadelHttpResponse.of(200,
                    "user=" + (opened.session() == null ? "" : opened.session().userId().value()));
        });
    }

    @Test
    void givesTheSessionToTheApplication() {
        App a = who();
        assertEquals("user=", a.get("/who").body());
        a.get("/auth/login");
        assertEquals("user=ada", a.get("/who").body());
    }

    @Test
    void reachesTheHandlerAsAGuest() {
        assertEquals("user=", who().get("/who").body());
    }

    @Test
    void logsInGivesTheSessionAndLogsOut() {
        App a = who();
        a.get("/auth/login");
        assertEquals("user=ada", a.get("/who").body());
        assertEquals(303, a.step("POST", "/auth/logout", "").status());
        assertEquals("user=", a.get("/who").body());
    }

    @Test
    void theMiddlewareTreatsAChangedCookieAsAGuest() {
        App a = who();
        a.get("/auth/login");
        a.jar.replaceAll((name, value) -> "x" + value);
        assertEquals("user=", a.get("/who").body());
    }

    @Test
    void guardsAnApiAndLeavesTheBodyToTheHandler() {
        App a = protect(app("zitadel"));
        a.on("/api", a.auth.resource(API).guard(), (request, context) -> ZitadelHttpResponse.of(200, request.text()));
        a.on("/signed", (request, context) -> ZitadelProceed.anonymous(),
                (request, context) -> ZitadelHttpResponse.of(200, request.text()));
        assertEquals(401, a.send("POST", "/api", null, "hello").status());
        var token = a.get("/orders").header("x-token");
        assertEquals("hello", a.send("POST", "/api", null, "hello", "authorization", "Bearer " + token).body());
        assertEquals("hello", a.send("POST", "/signed", null, "hello").body());
    }
}
