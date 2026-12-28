package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.identifier.ZitadelRole;
import com.zitadel.auth.permission.ZitadelAction;
import com.zitadel.auth.port.ZitadelHttpResponse;

class PermissionSpec {
    @Test
    void theRolesOfATokenAnswerQuestions() {
        App a = app("zitadel");
        a.on("/can", a.auth.guards().login(), (request, context) -> {
            var p = context.open(a.auth.sessions(), request).session().principal(a.auth.dialect());
            boolean right = a.auth.can(p, ZitadelRole.of("admin")) && !a.auth.can(p, ZitadelRole.of("owner"));
            return ZitadelHttpResponse.of(right ? 200 : 500);
        });
        assertEquals(200, a.get("/can").status());
    }

    @Test
    void anActionWithoutADecisionPointIsRefused() {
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
