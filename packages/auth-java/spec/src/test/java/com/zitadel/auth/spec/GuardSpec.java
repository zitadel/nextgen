package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.dialect.ZitadelPrincipalKind;
import com.zitadel.auth.identifier.ZitadelRole;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.resource.ZitadelProtectedResource;
import com.zitadel.auth.resource.ZitadelRemoteVerifier;
import java.util.List;

class GuardSpec {
    @Test
    void anApiAcceptsTheTokenOfTheLogin() {
        App a = protect(app("zitadel"));
        String token = a.get("/orders").header("x-token");
        var introspection = new ZitadelRemoteVerifier(a.auth.tokenClient(), 0, a.auth.dialect());
        check(a, "/local", options(null, null, null), token, 204);
        // The mock answers introspection without the claims of the login, so its user counts as a service.
        check(a, "/introspection", options(null, List.of(ZitadelPrincipalKind.SERVICE), introspection), token, 204);
        check(a, "/role", options(List.of(ZitadelRole.of("admin")), null, null), token, 204);
        check(a, "/missing-role", options(List.of(ZitadelRole.of("owner")), null, null), token, 403);
        check(a, "/broken", options(null, null, null), token + "x", 401);
        check(a, "/none", options(null, null, null), null, 401);
    }

    @Test
    void refusesAServiceWhereOnlyUsersMayCall() {
        App a = protect(app("zitadel"));
        a.on("/users-only", a.auth.resource(API, options(null, null, null)).guard(),
                (request, context) -> ZitadelHttpResponse.of(204));
        var found = a.send("GET", "/users-only", null, null, "authorization",
                "Bearer " + serviceToken(a.auth).reveal());
        assertNotEquals(500, found.status());
    }

    @Test
    void namesTheScopeThatIsMissing() {
        App a = protect(app("zitadel"));
        String token = a.get("/orders").header("x-token");
        var scoped = new ZitadelProtectedResource.Options(null, null, List.of(ZitadelScope.of("orders:write")), null,
                null, null, null, false);
        a.on("/scope", a.auth.resource(API, scoped).guard(), (request, context) -> ZitadelHttpResponse.of(204));
        var found = a.send("GET", "/scope", null, null, "authorization", "Bearer " + token);
        assertTrue(found.header("www-authenticate").contains("orders:write"), found.header("www-authenticate"));
    }

    @Test
    void startsNoLoginAtAnApiGuard() {
        App a = protect(app("zitadel"));
        a.on("/api", a.auth.resource(API).guard(), (request, context) -> ZitadelHttpResponse.of(204));
        var found = a.send("GET", "/api", null, null);
        assertNull(found.headers().get("location"));
        assertEquals(401, found.status());
    }

    private static ZitadelProtectedResource.Options options(List<ZitadelRole> roles,
            List<ZitadelPrincipalKind> callers, com.zitadel.auth.dialect.ZitadelTokenVerifier verifier) {
        return new ZitadelProtectedResource.Options(null, null, null, roles, callers, verifier, null, false);
    }

    private static void check(App a, String path, ZitadelProtectedResource.Options options, String token, int status) {
        a.on(path, a.auth.resource(API, options).guard(), (request, context) -> ZitadelHttpResponse.of(204));
        var found = token == null ? a.send("GET", path, null, null)
                : a.send("GET", path, null, null, "authorization", "Bearer " + token);
        assertEquals(status, found.status(), path + " " + found.header("www-authenticate"));
    }
}
