package com.zitadel.auth.policy;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.internal.Json;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

class PolicyTest {
    private static final String MCP_MALFORMED_RULES =
            "[{\"rols\":[\"a\"]},{\"public\":\"false\"},{\"roles\":[\"\"]},{\"login\":{\"maxAgeSeconds\":0}},{\"c" +
            "allers\":[]},{\"callers\":[\"robot\"]},{\"public\":true,\"roles\":[\"a\"]},\"public\",null]";

    private static final String POLICY_CASES =
            "[{\"name\":\"roles\",\"helper\":{\"roles\":[\"admin\"]},\"meta\":{\"com.zitadel/access\":{\"roles\":" +
            "[\"admin\"]}}},{\"name\":\"scopes\",\"helper\":{\"scopes\":[\"todos:read\",\"todos:write\"]},\"meta" +
            "\":{\"com.zitadel/access\":{\"scopes\":[\"todos:read\",\"todos:write\"]}}},{\"name\":\"create public\"," +
            "\"create\":{\"public\":true},\"meta\":{\"com.zitadel/access\":{\"public\":true}}},{\"name\":\"create with " +
            "callers and visibility\",\"create\":{\"scopes\":[\"a\"],\"callers\":[\"user\"],\"visibleToEveryone\":true}," +
            "\"meta\":{\"com.zitadel/access\":{\"scopes\":[\"a\"],\"callers\":[\"user\"],\"visibleToEveryone\":true}}}," +
            "{\"name\":\"create with nothing\",\"create\":{},\"meta\":{}}]";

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
            var rules = Json.list(Json.parse(MCP_MALFORMED_RULES));
            for (int i = 0; i < rules.size(); i++) {
                var rule = rules.get(i);
                assertThrows(RuntimeException.class, () -> ZitadelPolicy.parse(rule), String.valueOf(i));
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
    class PolicyCases {
        @Test
        void writeAndReadTheSharedMetadata() {
            for (var one : Json.list(Json.parse(POLICY_CASES))) {
                Map<String, Object> c = Json.map(one);
                var meta = Json.map(c.get("meta"));
                var access = meta.get(ZitadelPolicy.ACCESS_KEY);
                if (access != null) {
                    assertDoesNotThrow(() -> ZitadelPolicy.parse(access), Json.text(c.get("name")));
                }
                var helper = Json.map(c.get("helper"));
                if (helper.containsKey("roles") && helper.size() == 1) {
                    assertSame(meta, ZitadelPolicy.ofRoles(Json.texts(helper.get("roles")).toArray(String[]::new)),
                            meta);
                }
                if (helper.containsKey("scopes") && helper.size() == 1) {
                    assertSame(meta, ZitadelPolicy.ofScopes(Json.texts(helper.get("scopes")).toArray(String[]::new)),
                            meta);
                }
            }
        }
    }
}
