package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.dialect.ZitadelV5Dialect;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.login.ZitadelLoginStartOptions;
import com.zitadel.auth.port.ZitadelHttpResponse;
import java.net.URI;
import java.util.List;
import java.util.concurrent.atomic.AtomicReference;

class ResourceTokenSpec {
    private static App start(String issuer, ZitadelAuthOptions.Builder options) {
        App a = app(issuer, options);
        return a.on("/start", (request, context) -> {
            var started = a.auth.login().start(request,
                    ZitadelLoginStartOptions.builder().returnTo("/token").resources(List.of(BILLING)).build());
            var out = ZitadelHttpResponse.redirect(started.location());
            for (String cookie : started.cookies()) {
                out = out.addHeader("set-cookie", cookie);
            }
            return out;
        });
    }

    /** Logs in with a request for the billing API, then asks twice for a token of the resource. */
    private static String billed(String issuer, ZitadelResourceUrl resource, Faults faults) {
        App a = start(issuer, ZitadelAuthOptions.builder().http(faults));
        a.on("/token", a.auth.guards().login(), (request, context) -> {
            try {
                var session = context.open(a.auth.sessions(), request).session();
                var next = a.auth.tokens().accessTokenFor(session, resource);
                next = a.auth.tokens().accessTokenFor(next, resource);
                return ZitadelHttpResponse.of(200, next.accessTokenFor(resource) == null ? "" : "token");
            } catch (ZitadelAuthException e) {
                return ZitadelHttpResponse.of(200, e.code().wire());
            }
        });
        return a.get("/start").body();
    }

    @Test
    void aLoginGetsATokenForAnotherApiOnce() {
        var faults = new Faults();
        assertEquals("token", billed("plain", BILLING, faults));
        assertEquals(1, faults.renewals.get());
    }

    @Test
    void aTokenForAnApiThatTheLoginDidNotAskForIsRefused() {
        var faults = new Faults();
        assertEquals("config_invalid",
                billed("plain", ZitadelResourceUrl.of("https://payroll.example.com"), faults));
        assertEquals(0, faults.renewals.get());
    }

    /** This issuer of the mock server names only the orders API in "aud". */
    @Test
    void aTokenWithAnotherAudienceIsRefused() {
        assertEquals("token_invalid", billed("zitadel", BILLING, new Faults()));
    }

    /** A nextgen server grants the API of a login only, and refuses another one with invalid_target. */
    @Test
    void aResourceWithoutAGrantStartsALoginForIt() {
        var faults = new Faults();
        faults.code = "invalid_target";
        App a = app("plain", ZitadelAuthOptions.builder().http(faults).dialect(new ZitadelV5Dialect()));
        var login = new AtomicReference<URI>();
        a.on("/token", a.auth.guards().login(), (request, context) -> {
            var session = context.open(a.auth.sessions(), request).session();
            faults.refuse = true;
            try {
                a.auth.tokens().accessTokenFor(session.toBuilder().resourceTokens(java.util.Map.of())
                        .requestedResources(java.util.Map.of(BILLING,
                        com.zitadel.auth.identifier.ZitadelProjectId.of("p1"))).build(), BILLING);
            } catch (ZitadelAuthException e) {
                if (e.code() == ZitadelErrorCode.LOGIN_REQUIRED) {
                    login.set(e.loginUrl());
                }
            }
            return ZitadelHttpResponse.of(200);
        });
        a.get("/token");
        assertNotNull(login.get());
        var to = a.send("GET", login.get().toString(), null, null).header("location");
        assertTrue(to.contains("resource=https%3A%2F%2Fbilling.example.com"), to);
    }
}
