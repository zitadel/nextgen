package com.zitadel.auth.authzen;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.Vectors;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.policy.ZitadelPolicy;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;

class ExpressionTest {
    private final ZitadelCelSubset cel = new ZitadelCelSubset();

    // Filling a whole mapping and refusing one is in the COAZ tests of the policy, which holds that code.
    @Nested
    class CELSubset {
        private final Map<String, Object> token = Map.of("sub", "u");
        private final Object params = Map.of("arguments", Map.of("id", "7", "list", List.of(1)));

        @ParameterizedTest
        @CsvSource({"$token.sub,u", "$params.arguments.id,7", "literal,literal", "$$x,$x"})
        void fills(String expression, String value) {
            assertEquals(new ZitadelExpressionEvaluator.Found(true, value), cel.evaluate(expression, token, params));
        }

        @Test
        void leavesAMissingOptionalKeyOut() {
            assertFalse(cel.evaluate("$token.?client_id", token, params).present());
        }

        @ParameterizedTest
        @ValueSource(strings = {
            "$token.missing", "$token.constructor", "$other.x", "$token.sub + 'x'", "$params.arguments.list[0]"
        })
        void refuses(String expression) {
            var error = assertThrows(ZitadelAuthException.class, () -> cel.evaluate(expression, token, params));
            assertTrue(error.getMessage().contains("expression"), error.getMessage());
        }

        @Test
        void buildsTheMetaKey() {
            assertTrue(ZitadelPolicy.coazOf("refund", "invoice", "$params.arguments.id")
                    .containsKey(ZitadelPolicy.COAZ_KEY));
        }

        @Test
        void answersTheSharedExpressions() {
            var file = Vectors.file("coaz");
            var shared = Vectors.map(file.get("token"));
            for (var one : Vectors.cases("coaz", "expressions")) {
                Map<String, Object> c = one.map();
                var found = cel.evaluate("$" + c.get("expression"), shared, file.get("params"));
                if (Boolean.TRUE.equals(c.get("absent"))) {
                    assertFalse(found.present(), Vectors.text(c.get("expression")));
                } else {
                    assertEquals(Json.write(c.get("value")), Json.write(found.value()),
                            Vectors.text(c.get("expression")));
                }
                one.passed();
            }
            for (var one : Vectors.cases("coaz", "refused")) {
                String refused = one.text();
                assertThrows(RuntimeException.class,
                        () -> cel.evaluate("$" + refused, shared, file.get("params")), refused);
                one.passed();
            }
        }
    }
}
