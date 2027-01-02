package com.zitadel.auth.dialect;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelAudience;
import com.zitadel.auth.identifier.ZitadelIdpId;
import com.zitadel.auth.identifier.ZitadelIssuer;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.identifier.ZitadelRole;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.identifier.ZitadelTeamId;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.jose.ZitadelClaims;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import static org.junit.jupiter.api.Assertions.*;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;

class DialectTest {
    private static final String ROLES_CASES =
            "[{\"name\":\"v4 user\",\"dialect\":\"v4\",\"claims\":{\"sub\":\"1\",\"client_id\":\"2@shop\",\"amr\"" +
            ":[\"pwd\"],\"urn:zitadel:iam:user:resourceowner:id\":\"acme\",\"urn:zitadel:iam:org:project:roles\":" +
            "{\"admin\":{\"acme\":\"acme.example.com\"},\"reader\":{\"other\":\"other.example.com\"}}},\"kind\":" +
            "\"user\",\"team\":\"acme\",\"roles\":{\"admin\":[\"acme\"],\"reader\":[\"other\"]}},{\"name\":\"v4 t" +
            "oken without login claims\",\"dialect\":\"v4\",\"claims\":{\"sub\":\"1\",\"client_id\":\"2@shop\"}," +
            "\"kind\":\"service\",\"team\":\"\",\"roles\":{}},{\"name\":\"v4 introspected machine\",\"dialect\":" +
            "\"v4\",\"claims\":{\"sub\":\"3\",\"client_id\":\"job\",\"username\":\"job\",\"amr\":[\"pwd\"],\"auth" +
            "_time\":1700000000},\"kind\":\"service\",\"team\":\"\",\"roles\":{}},{\"name\":\"client credentials" +
            "\",\"dialect\":\"v4\",\"claims\":{\"sub\":\"job\",\"client_id\":\"job\",\"amr\":[\"pwd\"]},\"kind\":" +
            "\"service\",\"team\":\"\",\"roles\":{}},{\"name\":\"v4 signed token of a person\",\"dialect\":\"v4\"" +
            ",\"claims\":{\"sub\":\"1\",\"client_id\":\"2\",\"aud\":[\"9\",\"2\",\"7\"]},\"kind\":\"user\",\"team" +
            "\":\"\",\"roles\":{}},{\"name\":\"v4 signed token of a machine\",\"dialect\":\"v4\",\"claims\":{\"su" +
            "b\":\"3\",\"client_id\":\"job\",\"aud\":[\"7\"]},\"kind\":\"service\",\"team\":\"\",\"roles\":{}},{" +
            "\"name\":\"v4 personal access token\",\"dialect\":\"v4\",\"claims\":{\"sub\":\"405716508086960131\"," +
            "\"aud\":[\"405716530299404291\",\"405716530249072643\"]},\"kind\":\"service\",\"team\":\"\",\"roles" +
            "\":{}},{\"name\":\"v4 jwt-bearer machine\",\"dialect\":\"v4\",\"claims\":{\"sub\":\"4057165080869601" +
            "31\",\"client_id\":\"api-user\",\"username\":\"api-user\",\"aud\":[\"405716530249072643\"],\"auth_ti" +
            "me\":1798321896},\"kind\":\"service\",\"team\":\"\",\"roles\":{}},{\"name\":\"v5 user with roles\"," +
            "\"dialect\":\"v5\",\"claims\":{\"sub\":\"u1\",\"client_id\":\"app\",\"sid\":\"z1\",\"team_id\":\"acm" +
            "e\",\"roles\":[\"admin\",\"reader\"]},\"kind\":\"user\",\"team\":\"acme\",\"roles\":{\"admin\":[\"ac" +
            "me\"],\"reader\":[\"acme\"]}},{\"name\":\"v5 service\",\"dialect\":\"v5\",\"claims\":{\"sub\":\"svc" +
            "\",\"client_id\":\"svc\",\"team_id\":\"acme\",\"roles\":[\"writer\"]},\"kind\":\"service\",\"team\":" +
            "\"acme\",\"roles\":{\"writer\":[\"acme\"]}},{\"name\":\"v5 token for its own client\"" +
            ",\"dialect\":\"v5\",\"claims\":{\"sub\":\"svc-id\",\"client_id\":\"job\",\"aud\":[\"job\"]},\"kind\"" +
            ":\"user\",\"team\":\"\",\"roles\":{}}]";

    private static ZitadelPrincipal v4(String claims) {
        return new ZitadelV4Dialect().principal(new ZitadelClaims(Json.object(claims)),
                ZitadelAccessToken.of("secret-token"));
    }

    private static ZitadelPrincipal v4(Map<String, Object> claims) {
        return new ZitadelV4Dialect().principal(new ZitadelClaims(claims), ZitadelAccessToken.of("secret-token"));
    }

    private static ZitadelPrincipal v5(String claims) {
        return new ZitadelV5Dialect().principal(new ZitadelClaims(Json.object(claims)),
                ZitadelAccessToken.of("secret-token"));
    }

    @Test
    void readsRolesWithTheirOrganizations() {
        var p = v4("{\"sub\":\"u\",\"auth_time\":10,\"scope\":\"a b\",\"act\":{\"sub\":\"boss\"},"
                + "\"urn:zitadel:iam:user:resourceowner:id\":\"t1\","
                + "\"urn:zitadel:iam:org:project:roles\":{\"admin\":{\"t2\":\"x\"}}}");
        var admin = ZitadelRole.of("admin");
        assertEquals("user", p.kind().wire());
        assertEquals("t1", p.team().value());
        assertEquals("boss", p.actor().value());
        assertTrue(p.holds(admin, ZitadelTeamId.of("t2")));
        assertFalse(p.holds(admin, ZitadelTeamId.of("t1")));
        assertTrue(p.hasScope(ZitadelScope.of("b")));
        assertFalse(p.holds(admin, p.team()));
        assertTrue(p.withTeam(ZitadelTeamId.of("t2")).holds(admin, ZitadelTeamId.of("t2")));
    }

    @Test
    void readsNoRoleOfAnotherProjectAndKeepsTheTokenOutOfTheJSON() {
        var p = v4("{\"sub\":\"u\",\"urn:zitadel:iam:org:project:999:roles\":{\"owner\":{\"t1\":\"x\"}}}");
        assertFalse(p.hasRole(ZitadelRole.of("owner")));
        assertFalse(p.toString().contains("secret-token"));
    }

    @Nested
    class ServiceIsNeverTakenForAUser {
        @Test
        void knowsAServiceTokenAndRefusesATokenWithoutASubject() {
            assertEquals("service", v4("{\"sub\":\"s\",\"client_id\":\"s\"}").kind().wire());
            var error = assertThrows(ZitadelAuthException.class, () -> v4("{}"));
            assertEquals(ZitadelErrorCode.TOKEN_INVALID, error.code());
        }

        @Test
        void takesForAService() {
            for (var in : List.of("{\"sub\":\"job\",\"client_id\":\"job\",\"auth_time\":1}",
                    "{\"sub\":\"123\",\"client_id\":\"job\"}")) {
                assertEquals("service", v4(in).kind().wire(), in);
            }
        }
    }

    @Nested
    class Scopes {
        @Test
        void buildsTheScopesOfATeamAProviderAndAProject() {
            var got = new ZitadelV4Dialect().scopes(ZitadelTeamId.of("t"), ZitadelIdpId.of("i"),
                    List.of(ZitadelProjectId.of("p"))).stream().map(ZitadelScope::value).toList();
            assertTrue(got.containsAll(List.of("urn:zitadel:iam:org:id:t", "urn:zitadel:iam:org:idp:id:i",
                    "urn:zitadel:iam:org:project:id:p:aud")), got.toString());
        }

        @Test
        void addsNoScopeOnV5WithoutATeam() {
            assertEquals(List.of(), new ZitadelV5Dialect().scopes(null, null, List.of()));
        }
    }

    @Nested
    class V5Principal {
        @Test
        void usesTeamClaimsAndScopes() {
            assertEquals(List.of("team:t"), new ZitadelV5Dialect().scopes(ZitadelTeamId.of("t"), null, List.of())
                    .stream().map(ZitadelScope::value).toList());
            var p = v5("{\"sub\":\"u\",\"sid\":\"s\",\"team_id\":\"t\",\"roles\":[\"r\"]}");
            assertTrue(p.holds(ZitadelRole.of("r"), ZitadelTeamId.of("t")));
        }

        @Test
        void dropsAnEmptyRoleName() {
            var p = v5("{\"sub\":\"u\",\"sid\":\"s\",\"team_id\":\"t\",\"roles\":[\"\",\"r\"]}");
            assertEquals(List.of(ZitadelRole.of("r")), p.roles());
        }

        @Test
        void readsAPersonWithADelegationOrWithItsClientInTheAudience() {
            Map.of("{\"sub\":\"1\",\"client_id\":\"app\",\"aud\":[\"api\"],\"delegation_id\":\"d\"}", "user",
                    "{\"sub\":\"1\",\"client_id\":\"app\",\"aud\":[\"api\"],\"delegation_id\":\"\"}", "service",
                    "{\"sub\":\"1\",\"client_id\":\"app\",\"aud\":[\"api\"]}", "service",
                    "{\"sub\":\"1\",\"client_id\":\"app\",\"aud\":[\"app\"]}", "user",
                    "{\"sub\":\"app\",\"client_id\":\"app\",\"aud\":[\"app\"]}", "service",
                    "{\"sub\":\"app\",\"client_id\":\"app\",\"aud\":[\"api\"],\"delegation_id\":\"d\"}", "service")
                    .forEach((claims, kind) -> assertEquals(kind, v5(claims).kind().wire(), claims));
        }
    }

    @Nested
    class Expectation {
        @Test
        void needsAnIssuerAndAnAudience() {
            var issuer = ZitadelIssuer.of("https://i.example");
            var error = assertThrows(ZitadelAuthException.class, () -> new ZitadelExpectation(issuer, List.of(), null));
            assertEquals("expectation", error.field());
            assertDoesNotThrow(() -> new ZitadelExpectation(issuer, ZitadelAudience.of("a")));
        }

        @Test
        void keepsItsIssuerAndAudiences() {
            var want = new ZitadelExpectation(ZitadelIssuer.of("https://i.example"), ZitadelAudience.of("a"));
            assertEquals("https://i.example", want.issuer().value());
            assertEquals(List.of(ZitadelAudience.of("a")), want.audiences());
        }

        @Test
        void matches() {
            var want = new ZitadelExpectation(ZitadelIssuer.of("https://i.example"), ZitadelAudience.of("a"));
            var signer = com.zitadel.auth.TestKeys.signer();
            var jwt = new com.zitadel.auth.jose.ZitadelJwt();
            var verifier = new com.zitadel.auth.resource.ZitadelLocalVerifier(
                    () -> id -> List.of(signer.publicKey()), new ZitadelV4Dialect(), jwt, null);
            long exp = java.time.Instant.now().getEpochSecond() + 60;
            Map.of("{\"iss\":\"https://i.example\",\"aud\":\"a\"}", true,
                    "{\"iss\":\"https://i.example\",\"aud\":[\"x\",\"a\"]}", true,
                    "{\"iss\":\"https://i.example\",\"aud\":\"a/\"}", false,
                    "{\"iss\":\"https://i.example/\",\"aud\":\"a\"}", false,
                    "{\"iss\":\"https://i.example\"}", false).forEach((claims, ok) -> {
                        var all = new LinkedHashMap<>(Json.object(claims));
                        all.put("sub", "u");
                        all.put("exp", exp);
                        var token = ZitadelAccessToken.of(jwt.sign(all, signer, Map.of("typ", "at+jwt")));
                        if (ok) {
                            verifier.verify(token, want);
                        } else {
                            assertThrows(ZitadelAuthException.class, () -> verifier.verify(token, want), claims);
                        }
                    });
        }
    }

    @Nested
    class ASignedV4TokenIsAUserOnlyWithTheApplicationInItsAudience {
        @Test
        void reads() {
            Map.of("{\"sub\":\"1\",\"client_id\":\"2\",\"aud\":[\"9\",\"2\",\"7\"]}", "user",
                    "{\"sub\":\"3\",\"client_id\":\"job\",\"aud\":[\"7\"]}", "service",
                    "{\"sub\":\"1\",\"client_id\":\"2\"}", "service",
                    "{\"sub\":\"job\",\"client_id\":\"job\",\"aud\":[\"job\"]}", "service",
                    "{\"sub\":\"1\",\"aud\":[\"7\"]}", "service")
                    .forEach((claims, kind) -> assertEquals(kind, v4(claims).kind().wire(), claims));
        }
    }

    @Nested
    class AnIntrospectedMachineIsNotAUser {
        @Test
        void reads() {
            Map.of("{\"sub\":\"3\",\"client_id\":\"job\",\"username\":\"job\"}", "service",
                    "{\"sub\":\"1\",\"client_id\":\"2@shop\",\"username\":\"ada\"}", "user",
                    "{\"sub\":\"1\",\"client_id\":\"ada\",\"username\":\"ada\",\"sid\":\"s\"}", "user",
                    "{\"sub\":\"job\",\"client_id\":\"job\",\"sid\":\"s\"}", "service")
                    .forEach((claims, kind) -> {
                        var all = new LinkedHashMap<>(Json.object(claims));
                        all.put("amr", List.of("pwd"));
                        all.put("auth_time", 1_700_000_000L);
                        assertEquals(kind, v4(all).kind().wire(), claims);
                    });
        }
    }

    @Test
    void roleVectors() {
        for (var one : Json.list(Json.parse(ROLES_CASES))) {
            Map<String, Object> c = Json.map(one);
            ZitadelDialect dialect = "v5".equals(c.get("dialect")) ? new ZitadelV5Dialect() : new ZitadelV4Dialect();
            var principal = dialect.principal(new ZitadelClaims(Json.map(c.get("claims"))),
                    ZitadelAccessToken.of("token"));
            String name = Json.text(c.get("name"));
            assertEquals(c.get("kind"), principal.kind().wire(), name);
            assertEquals(c.get("team"), principal.team() == null ? "" : principal.team().value(), name);
            var roles = Json.map(c.get("roles"));
            assertEquals(roles.size(), principal.roles().size(), name);
            roles.forEach((role, teams) -> Json.texts(teams).forEach(team -> assertTrue(principal.holds(
                    ZitadelRole.of(role), ZitadelTeamId.of(team)), name)));
        }
    }

    @Test
    void hasNoOtherRole() {
        for (var one : Json.list(Json.parse(ROLES_CASES))) {
            Map<String, Object> c = Json.map(one);
            ZitadelDialect dialect = "v5".equals(c.get("dialect")) ? new ZitadelV5Dialect() : new ZitadelV4Dialect();
            var principal = dialect.principal(new ZitadelClaims(Json.map(c.get("claims"))),
                    ZitadelAccessToken.of("token"));
            var expected = Json.map(c.get("roles"));
            for (var team : expected.values().stream().flatMap(teams -> Json.texts(teams).stream()).toList()) {
                for (var role : principal.roles(ZitadelTeamId.of(team))) {
                    assertTrue(Json.texts(expected.get(role.value())).contains(team), Json.text(c.get("name")));
                }
            }
        }
    }
}
