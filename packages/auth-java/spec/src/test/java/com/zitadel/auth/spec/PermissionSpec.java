package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.authzen.ZitadelAuthZenDecider;
import com.zitadel.auth.authzen.ZitadelEntity;
import com.zitadel.auth.authzen.ZitadelEvaluation;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import com.zitadel.auth.identifier.ZitadelRole;
import com.zitadel.auth.permission.ZitadelAction;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.port.ZitadelJdkHttp;
import java.time.Duration;
import java.util.List;
import java.util.Map;

class PermissionSpec {
    @ParameterizedTest(name = "answers a user with the role {0} with {1}")
    @CsvSource({"admin,200", "owner,403"})
    void answersAUserWithTheRoleWith(String role, int status) {
        App a = app("zitadel");
        a.on("/can", a.auth.guards().login(), (request, context) -> {
            var p = context.open(a.auth.sessions(), request).session().principal(a.auth.dialect());
            return ZitadelHttpResponse.of(a.auth.can(p, ZitadelRole.of(role)) ? 200 : 403);
        });
        assertEquals(status, a.get("/can").status());
    }

    @Test
    void allowsNothing() {
        var decider = new ZitadelAuthZenDecider(new ZitadelAuthZenDecider.Source("https://127.0.0.1:1",
                new ZitadelJdkHttp(), Duration.ofSeconds(2), () -> null),
                new ZitadelAuthZenDecider.Options("https://127.0.0.1:1", null, null, null, Duration.ofSeconds(2)));
        var question = new ZitadelEvaluation(new ZitadelEntity("identity", "ada"), "read",
                new ZitadelEntity("doc", "1"), Map.of());
        var error = assertThrows(ZitadelAuthException.class, () -> decider.evaluate(List.of(question)));
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code());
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
