package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.resource.ZitadelProtectedResource;

class ProblemDetailsSpec {
    @Test
    void isAProblemDocumentWhenTheApiAsksForIt() {
        App a = app("zitadel");
        a.on("/api", a.auth.resource(API, new ZitadelProtectedResource.Options(null, null, null, null, null, null,
                null, true)).guard(), whoami(a.auth));
        var found = a.get("/api");
        assertEquals(401, found.status());
        assertEquals("application/problem+json", found.header("content-type").split(";")[0]);
        assertTrue(found.header("www-authenticate").contains("Bearer"), found.header("www-authenticate"));
    }

    @Test
    void aRefusalHasNoBodyWithoutTheOption() {
        App a = app("zitadel");
        a.on("/api", a.auth.resource(API).guard(), whoami(a.auth));
        var found = a.get("/api");
        assertEquals(401, found.status());
        assertEquals("", found.body());
    }
}
