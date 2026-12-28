package com.zitadel.auth.policy;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.Vectors;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.internal.Json;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

class PolicyTest {
    private static void refused(String json) {
        var error = assertThrows(ZitadelAuthException.class, () -> ZitadelPolicy.parse(Json.parse(json)), json);
        assertEquals("access", error.field());
    }

    private static void assertSame(Object want, Object got, Object message) {
        assertEquals(Json.parse(Json.write(want)), Json.parse(Json.write(got)), String.valueOf(message));
    }

    @Nested
    class RuleWritesTheVisibility {
        @Test
        void writesTheWireForm() {
            var meta = ZitadelPolicy.builder().roles("admin").team(new ZitadelTeamRule(null, "team_id")).meta();
            assertSame(Map.of(ZitadelPolicy.ACCESS_KEY,
                    Map.of("roles", List.of("admin"), "team", Map.of("argument", "team_id"))), meta, "meta");
        }
    }

    @Nested
    class ParseRule {
        @ParameterizedTest
        @ValueSource(strings = {
            "{\"public\":true,\"scopes\":[\"a\"]}", "{\"visibleToEveryone\":\"yes\"}",
            "{\"public\":true,\"visibleToEveryone\":true}", "{\"public\":\"false\"}", "{\"other\":1}",
            "{\"scopes\":[\"\"]}", "{\"callers\":[]}", "{\"callers\":[\"robot\"]}",
            "{\"login\":{\"maxAgeSeconds\":0}}", "{\"team\":{\"name\":\"x\"}}", "\"text\""
        })
        void refusesTheMalformedRule(String rule) {
            refused(rule);
        }

        @Test
        void refusesTheSharedMalformedRules() {
            for (var one : Vectors.cases("mcp", "malformedRules")) {
                assertThrows(RuntimeException.class, () -> ZitadelPolicy.parse(one.value()), one.id());
                one.passed();
            }
        }
    }

    @Nested
    class RuleWritesTheProof {
        @Test
        void writesAndReadsIt() {
            var written = ZitadelPolicy.builder().proof(ZitadelProof.DPOP).meta();
            assertSame(Map.of(ZitadelPolicy.ACCESS_KEY, Map.of("proof", "dpop")), written, "meta");
            assertEquals(ZitadelProof.DPOP, ZitadelPolicy.parse(written.get(ZitadelPolicy.ACCESS_KEY)).proof());
        }

        @ParameterizedTest
        @ValueSource(strings = {"\"mtls\"", "\"\"", "\"DPoP\"", "true", "null"})
        void refusesTheProof(String proof) {
            refused("{\"proof\":" + proof + "}");
        }

        @Test
        void refusesAPublicRuleWithAProof() {
            refused("{\"public\":true,\"proof\":\"dpop\"}");
        }
    }

    @Nested
    class PolicyVectors {
        @Test
        void writeAndReadTheSharedMetadata() {
            for (var one : Vectors.cases("policy", "cases")) {
                Map<String, Object> c = one.map();
                var meta = Vectors.map(c.get("meta"));
                var access = meta.get(ZitadelPolicy.ACCESS_KEY);
                if (access != null) {
                    assertDoesNotThrow(() -> ZitadelPolicy.parse(access), Vectors.text(c.get("name")));
                }
                var helper = Vectors.map(c.get("helper"));
                if (helper.containsKey("roles") && helper.size() == 1) {
                    assertSame(meta, ZitadelPolicy.ofRoles(Json.texts(helper.get("roles")).toArray(String[]::new)),
                            meta);
                }
                if (helper.containsKey("scopes") && helper.size() == 1) {
                    assertSame(meta, ZitadelPolicy.ofScopes(Json.texts(helper.get("scopes")).toArray(String[]::new)),
                            meta);
                }
                if (helper.get("coaz") instanceof List<?> coaz) {
                    String id = coaz.get(2) instanceof Map<?, ?> arg ? ZitadelPolicy.arg((String) arg.get("arg"))
                            : (String) coaz.get(2);
                    assertSame(meta, ZitadelPolicy.coazOf((String) coaz.get(0), (String) coaz.get(1), id), meta);
                }
                one.passed();
            }
        }
    }
}
