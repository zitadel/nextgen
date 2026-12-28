package com.zitadel.auth.dialect;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.identifier.ZitadelAudience;
import com.zitadel.auth.identifier.ZitadelIdpId;
import com.zitadel.auth.identifier.ZitadelIssuer;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.identifier.ZitadelRole;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.identifier.ZitadelTeamId;
import java.util.List;
import static org.junit.jupiter.api.Assertions.*;
import org.junit.jupiter.api.Test;
import java.util.Map;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.jose.ZitadelClaims;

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
            "\"acme\",\"roles\":{\"writer\":[\"acme\"]}},{\"name\":\"v5 service with its client in the audience\"" +
            ",\"dialect\":\"v5\",\"claims\":{\"sub\":\"svc-id\",\"client_id\":\"job\",\"aud\":[\"job\"]},\"kind\"" +
            ":\"service\",\"team\":\"\",\"roles\":{}}]";

    @Test
    void roleCases() {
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
                    com.zitadel.auth.identifier.ZitadelRole.of(role),
                    com.zitadel.auth.identifier.ZitadelTeamId.of(team)), name)));
        }
    }

    private static ZitadelPrincipal v4(String claims) {
        return new ZitadelV4Dialect().principal(new ZitadelClaims(Json.object(claims)),
                ZitadelAccessToken.of("secret-token"));
    }

    @Test
    void v4Principal() {
        var p = v4("{\"sub\":\"u\",\"client_id\":\"app\",\"auth_time\":1,\"scope\":\"a b\",\"act\":{\"sub\":\"support\"},"
                + "\"urn:zitadel:iam:user:resourceowner:id\":\"t1\","
                + "\"urn:zitadel:iam:org:project:roles\":{\"admin\":{\"t1\":\"x.com\"}},"
                + "\"urn:zitadel:iam:org:project:999:roles\":{\"owner\":{\"t1\":\"x.com\"}}}");
        assertEquals("user", p.kind().wire());
        assertEquals("t1", p.team().value());
        assertTrue(p.hasScope(ZitadelScope.of("b")));
        assertEquals("support", p.actor().value());
        assertTrue(p.holds(ZitadelRole.of("admin"), ZitadelTeamId.of("t1")));
        assertTrue(p.hasRole(ZitadelRole.of("admin")));
        assertFalse(p.holds(ZitadelRole.of("admin"), ZitadelTeamId.of("t2")));
        assertFalse(p.hasRole(ZitadelRole.of("owner")));
        assertFalse(p.toString().contains("secret-token"));
    }

    @Test
    void serviceIsNeverTakenForAUser() {
        for (var in : List.of("{\"sub\":\"job\",\"client_id\":\"job\",\"auth_time\":1}",
                "{\"sub\":\"123\",\"client_id\":\"job\"}")) {
            assertEquals("service", v4(in).kind().wire(), in);
        }
        assertThrows(ZitadelAuthException.class, () -> v4("{}"));
    }

    @Test
    void scopes() {
        var got = new ZitadelV4Dialect().scopes(ZitadelTeamId.of("acme"), ZitadelIdpId.of("entra"),
                List.of(ZitadelProjectId.of("7"))).stream().map(ZitadelScope::value).toList();
        assertTrue(got.containsAll(List.of("urn:zitadel:iam:org:id:acme", "urn:zitadel:iam:org:idp:id:entra",
                "urn:zitadel:iam:org:project:id:7:aud")), got.toString());
        assertEquals(List.of(), new ZitadelV5Dialect().scopes(null, null, List.of()));
    }

    @Test
    void v5Principal() {
        var p = new ZitadelV5Dialect().principal(new ZitadelClaims(Json.object(
                "{\"sub\":\"u\",\"sid\":\"s\",\"team_id\":\"t\",\"roles\":[\"admin\"]}")));
        assertTrue(p.holds(ZitadelRole.of("admin"), ZitadelTeamId.of("t")));
        assertEquals("user", p.kind().wire());
    }

    @Test
    void expectation() {
        var want = new ZitadelExpectation(ZitadelIssuer.of("https://i.example"), ZitadelAudience.of("a"));
        assertEquals("https://i.example", want.issuer().value());
        assertEquals(List.of(ZitadelAudience.of("a")), want.audiences());
        assertThrows(ZitadelAuthException.class,
                () -> new ZitadelExpectation(ZitadelIssuer.of("https://i.example"), List.of(), null));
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
                    var all = new java.util.LinkedHashMap<>(Json.object(claims));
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

    @Test
    void aSignedV4TokenIsAUserOnlyWithTheApplicationInItsAudience() {
        Map.of("{\"sub\":\"1\",\"client_id\":\"2\",\"aud\":[\"9\",\"2\",\"7\"]}", "user",
                "{\"sub\":\"3\",\"client_id\":\"job\",\"aud\":[\"7\"]}", "service",
                "{\"sub\":\"1\",\"client_id\":\"2\"}", "service",
                "{\"sub\":\"job\",\"client_id\":\"job\",\"aud\":[\"job\"]}", "service",
                "{\"sub\":\"1\",\"aud\":[\"7\"]}", "service")
                .forEach((claims, kind) -> assertEquals(kind, v4(claims).kind().wire(), claims));
    }

    @Test
    void anIntrospectedMachineIsNotAUser() {
        assertEquals("service", v4("{\"sub\":\"3\",\"client_id\":\"job\",\"username\":\"job\",\"amr\":[\"pwd\"],"
                + "\"auth_time\":1700000000}").kind().wire());
        assertEquals("user", v4("{\"sub\":\"1\",\"client_id\":\"2@shop\",\"username\":\"ada\",\"amr\":[\"pwd\"],"
                + "\"auth_time\":1700000000}").kind().wire());
    }

    @Test
    void aUsernameEqualToTheClientKeepsASessionAUser() {
        assertEquals("user", v4("{\"sub\":\"1\",\"client_id\":\"ada\",\"username\":\"ada\",\"sid\":\"s\"}")
                .kind().wire());
    }
}
