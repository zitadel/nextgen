package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.identifier.ZitadelTeamId;
import com.zitadel.auth.login.ZitadelLoginStartOptions;
import com.zitadel.auth.port.ZitadelHttpRequest;
import java.net.URLDecoder;
import java.nio.charset.StandardCharsets;

class TeamLoginSpec {
    private static String location(ZitadelLoginStartOptions options) {
        App a = app("zitadel");
        return URLDecoder.decode(a.auth.login()
                .start(ZitadelHttpRequest.get(a.url + "/auth/login"), options).location(), StandardCharsets.UTF_8);
    }

    @Test
    void aLoginForATeamAsksForTheTeam() {
        String to = location(ZitadelLoginStartOptions.builder().team(ZitadelTeamId.of("acme")).build());
        assertTrue(to.contains("urn:zitadel:iam:org:id:acme"), to);
    }

    @Test
    void aTeamLoginGivesASessionOfThatTeam() {
        App a = protect(app("zitadel"));
        a.get("/auth/login?team=acme&return_to=/orders");
        assertEquals("ada", a.get("/orders").body());
    }

    @Test
    void aTeamLoginIsRefusedWhenTheServerAnswersForAnotherTeam() {
        assertTrue(app("zitadel").get("/auth/login?team=other").status() >= 400);
    }

    @Test
    void aLoginWithoutATeamAsksForNone() {
        String to = location(ZitadelLoginStartOptions.none());
        assertFalse(to.contains("urn:zitadel:iam:org:id:"), to);
    }
}
