package com.zitadel.auth.policy;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.internal.Json;
import java.util.List;
import java.util.Map;

class PolicyTest {
    @Test
    void writesAndReadsTheSharedMetadata() {
        for (var one : com.zitadel.auth.Vectors.cases("policy", "cases")) {
            Map<String, Object> c = one.map();
            var meta = Vectors.map(c.get("meta"));
            var access = meta.get(ZitadelPolicy.ACCESS_KEY);
            if (access != null) {
                assertDoesNotThrow(() -> ZitadelPolicy.parse(access), Vectors.text(c.get("name")));
            }
            var helper = Vectors.map(c.get("helper"));
            if (helper.containsKey("roles") && helper.size() == 1) {
                assertSame(meta, ZitadelPolicy.ofRoles(Json.texts(helper.get("roles")).toArray(String[]::new)), meta);
            }
            if (helper.containsKey("scopes") && helper.size() == 1) {
                assertSame(meta, ZitadelPolicy.ofScopes(Json.texts(helper.get("scopes")).toArray(String[]::new)), meta);
            }
            if (helper.get("coaz") instanceof List<?> coaz) {
                String id = coaz.get(2) instanceof Map<?, ?> arg ? ZitadelPolicy.arg((String) arg.get("arg"))
                        : (String) coaz.get(2);
                assertSame(meta, ZitadelPolicy.coazOf((String) coaz.get(0), (String) coaz.get(1), id), meta);
            }
            one.passed();
        }
    }

    @Test
    void refusesTheSharedMalformedRules() {
        for (var one : com.zitadel.auth.Vectors.cases("mcp", "malformedRules")) {
            assertThrows(RuntimeException.class, () -> ZitadelPolicy.parse(one.value()), one.id());
            one.passed();
        }
    }

    private static void assertSame(Object want, Object got, Object message) {
        assertEquals(Json.parse(Json.write(want)), Json.parse(Json.write(got)), String.valueOf(message));
    }
}
