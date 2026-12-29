package com.zitadel.auth.permission;

import static org.junit.jupiter.api.Assertions.*;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.dialect.ZitadelV4Dialect;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelRole;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.identifier.ZitadelTeamId;
import com.zitadel.auth.jose.ZitadelClaims;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;

class PermissionTest {
    private static ZitadelPrincipal principal(boolean team) {
        Map<String, Object> claims = new LinkedHashMap<>(Map.of("sub", "ada", "auth_time", 1L, "scope",
                "orders:read", "urn:zitadel:iam:org:project:roles", Map.of("admin", Map.of("acme", "x"))));
        if (team) {
            claims.put("urn:zitadel:iam:user:resourceowner:id", "acme");
        }
        return new ZitadelV4Dialect().principal(new ZitadelClaims(claims));
    }

    private static ZitadelDecider actions(int count) {
        return new ZitadelDecider() {
            @Override
            public Set<String> answers() {
                return Set.of("action");
            }

            @Override
            public List<ZitadelAnswer> decide(List<ZitadelQuestion> questions) {
                return java.util.Collections.nCopies(count, ZitadelAnswer.allow());
            }
        };
    }

    @Test
    void decide() {
        var ada = principal(true);
        var object = new ZitadelObjectRef("document", "42");
        var questions = List.of(
                new ZitadelQuestion(ada, ZitadelRole.of("admin"), null, null),
                new ZitadelQuestion(ada, ZitadelRole.of("admin"), null, ZitadelTeamId.of("other")),
                new ZitadelQuestion(ada, ZitadelScope.of("orders:read"), null, null),
                new ZitadelQuestion(ada, ZitadelAction.of("edit"), object, null));
        var permissions = new ZitadelPermissions(
                List.of(new ZitadelRoleDecider(), new ZitadelScopeDecider(), actions(1)));
        assertEquals(List.of(true, false, true, true),
                permissions.decide(questions).stream().map(ZitadelAnswer::allowed).toList());
        var shortAnswer = new ZitadelPermissions(
                List.of(new ZitadelRoleDecider(), new ZitadelScopeDecider(), actions(0)));
        assertThrows(ZitadelAuthException.class, () -> shortAnswer.decide(questions));
        assertThrows(ZitadelAuthException.class, () -> new ZitadelPermissions().decide(questions.subList(3, 4)));
        assertThrows(RuntimeException.class, () -> new ZitadelScopeDecider().decide(questions.subList(0, 1)));
    }

    @Test
    void aRoleNeedsATeam() {
        var got = new ZitadelRoleDecider()
                .decide(List.of(new ZitadelQuestion(principal(false), ZitadelRole.of("admin"), null, null)));
        assertFalse(got.get(0).allowed());
    }

    @Test
    void refusesEmptyNames() {
        var action = assertThrows(ZitadelAuthException.class, () -> ZitadelAction.of(""));
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, action.code());
        assertEquals("action", action.field());
        var object = assertThrows(ZitadelAuthException.class, () -> new ZitadelObjectRef("", "1"));
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, object.code());
        assertEquals("object", object.field());
    }
}
