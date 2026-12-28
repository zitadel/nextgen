package com.zitadel.auth.dialect;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import java.util.Map;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.jose.ZitadelClaims;

class DialectTest {
    @Test
    void readsTheSharedRoles() {
        for (var one : com.zitadel.auth.Vectors.cases("roles", "cases")) {
            Map<String, Object> c = one.map();
            ZitadelDialect dialect = "v5".equals(c.get("dialect")) ? new ZitadelV5Dialect() : new ZitadelV4Dialect();
            var principal = dialect.principal(new ZitadelClaims(Vectors.map(c.get("claims"))),
                    ZitadelAccessToken.of("token"));
            String name = Vectors.text(c.get("name"));
            assertEquals(c.get("kind"), principal.kind().wire(), name);
            assertEquals(c.get("team"), principal.team() == null ? "" : principal.team().value(), name);
            var roles = Vectors.map(c.get("roles"));
            assertEquals(roles.size(), principal.roles().size(), name);
            roles.forEach((role, teams) -> Json.texts(teams).forEach(team -> assertTrue(principal.holds(
                    com.zitadel.auth.identifier.ZitadelRole.of(role),
                    com.zitadel.auth.identifier.ZitadelTeamId.of(team)), name)));
            one.passed();
        }
    }
}
