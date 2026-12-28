package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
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
    void theMiddlewareKeepsTheSessionOfARequest() {
        App a = who();
        assertEquals("user=", a.get("/who").body());
        a.get("/auth/login");
        assertEquals("user=ada", a.get("/who").body());
    }

    @Test
    void theMiddlewareTreatsAChangedCookieAsAGuest() {
        App a = who();
        a.get("/auth/login");
        a.jar.replaceAll((name, value) -> "x" + value);
        assertEquals("user=", a.get("/who").body());
    }
}
