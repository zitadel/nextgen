package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.identifier.ZitadelTeamId;
import com.zitadel.auth.port.ZitadelHttpResponse;

class TeamSwitchSpec {
    private static App switching(String team, boolean needsLogin) {
        App a = app("zitadel");
        return a.on("/switch", a.auth.guards().login(), (request, context) -> {
            var session = context.open(a.auth.sessions(), request).session();
            try {
                a.auth.sessions().switchTeam(session, ZitadelTeamId.of(team));
                return ZitadelHttpResponse.of(needsLogin ? 500 : 200);
            } catch (ZitadelAuthException e) {
                return ZitadelHttpResponse.of(needsLogin && e.code() == ZitadelErrorCode.LOGIN_REQUIRED ? 200 : 500);
            }
        });
    }

    @Test
    void anotherTeamNeedsANewLogin() {
        assertEquals(200, switching("other", true).get("/switch").status());
    }

    @Test
    void theTeamOfTheSessionNeedsNoNewLogin() {
        assertEquals(200, switching("acme", false).get("/switch").status());
    }
}
