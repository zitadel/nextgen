package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import com.zitadel.auth.identifier.ZitadelRole;
import com.zitadel.auth.permission.ZitadelAction;
import com.zitadel.auth.port.ZitadelHttpResponse;

class PermissionSpec {
    @ParameterizedTest(name = "answers a user with the role {0} with {1}")
    @CsvSource({"admin,200", "owner,403"})
    void answersAUserWithTheRoleWith(String role, int status) {
        App a = app("zitadel");
        a.on("/orders", a.auth.guards().role(ZitadelRole.of(role)), whoami(a.auth));
        assertEquals(status, a.get("/orders").status());
    }

    @Test
    void refusesAnActionWithoutADecisionPoint() {
        App a = app("zitadel");
        a.on("/can", a.auth.guards().login(), (request, context) -> {
            var p = context.open(a.auth.sessions(), request).session().principal(a.auth.dialect());
            boolean refused;
            try {
                refused = !a.auth.can(p, ZitadelAction.of("read"));
            } catch (ZitadelAuthException e) {
                refused = true;
            }
            return ZitadelHttpResponse.of(refused ? 200 : 500);
        });
        assertEquals(200, a.get("/can").status());
    }
}
