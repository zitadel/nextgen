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

    private static final List<ZitadelDecider> DECIDERS = List.of(new ZitadelRoleDecider(), new ZitadelScopeDecider());

    private static ZitadelQuestion role(ZitadelPrincipal who, String role, String team) {
        return new ZitadelQuestion(who, ZitadelRole.of(role), null, team == null ? null : ZitadelTeamId.of(team));
    }

    private static boolean allowed(ZitadelPermissions permissions, ZitadelQuestion question) {
        return permissions.decide(List.of(question)).get(0).allowed();
    }

    @Test
    void keepsRolesAndScopesApart() {
        var ada = principal(true);
        var permissions = new ZitadelPermissions(DECIDERS);
        assertTrue(allowed(permissions, role(ada, "admin", null)));
        assertFalse(allowed(permissions, new ZitadelQuestion(ada, ZitadelScope.of("admin"), null, null)));
        assertFalse(allowed(permissions, role(ada, "root", null)));
        assertTrue(allowed(permissions, new ZitadelQuestion(ada, ZitadelScope.of("orders:read"), null, null)));
    }

    @Test
    void looksAtTheNamedTeam() {
        assertFalse(allowed(new ZitadelPermissions(DECIDERS), role(principal(true), "admin", "other")));
    }

    @Test
    void givesAnActionToTheOwnDecider() {
        var object = new ZitadelObjectRef("document", "42");
        var own = new ZitadelPermissions(List.of(actions(1)));
        assertEquals(List.of(true), own.decide(List.of(new ZitadelQuestion(principal(true),
                ZitadelAction.of("edit"), object, null))).stream().map(ZitadelAnswer::allowed).toList());
    }

    @Test
    void givesConfigInvalidForAQuestionThatNothingCanAnswer() {
        var ada = principal(true);
        var action = new ZitadelQuestion(ada, ZitadelAction.of("read"), null, null);
        var error = assertThrows(ZitadelAuthException.class, () -> new ZitadelPermissions().decide(List.of(action)));
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
        var object = new ZitadelObjectRef("document", "1");
        var roleOnObject = new ZitadelQuestion(ada, ZitadelRole.of("a"), object, null);
        var refused = assertThrows(ZitadelAuthException.class,
                () -> new ZitadelPermissions(DECIDERS).decide(List.of(roleOnObject)));
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, refused.code());
    }

    @Test
    void deniesWhenADeciderAnswersNothing() {
        var empty = new ZitadelPermissions(List.of(actions(0)));
        var error = assertThrows(ZitadelAuthException.class, () -> empty.decide(List.of(
                new ZitadelQuestion(principal(true), ZitadelAction.of("read"), null, null))));
        assertEquals(ZitadelErrorCode.SERVER_REFUSED, error.code());
    }

    @Test
    void refusesARoleQuestionToTheScopeDecider() {
        var error = assertThrows(ZitadelAuthException.class,
                () -> new ZitadelScopeDecider().decide(List.of(role(principal(true), "admin", null))));
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
    }

    @Test
    void neverCountsARoleOfSomeTeamWhenTheCallerHasNoTeam() {
        var got = new ZitadelRoleDecider()
                .decide(List.of(new ZitadelQuestion(principal(false), ZitadelRole.of("admin"), null, null)));
        assertFalse(got.get(0).allowed());
    }

    @Test
    void refusesARoleThatBelongsToNoTeam() {
        var claims = new ZitadelClaims(Map.of("sub", "ada", "auth_time", 1L,
                "urn:zitadel:iam:org:project:roles", Map.of("admin", Map.of())));
        var nextgen = new ZitadelV4Dialect().principal(claims);
        var got = new ZitadelRoleDecider()
                .decide(List.of(new ZitadelQuestion(nextgen, ZitadelRole.of("admin"), null, null)));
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
