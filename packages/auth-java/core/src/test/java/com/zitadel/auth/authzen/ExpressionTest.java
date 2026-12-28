package com.zitadel.auth.authzen;

import static org.junit.jupiter.api.Assertions.*;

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
    private static final String COAZ =
            "{\"token\":{\"sub\":\"ada\",\"aud\":[\"x\"]},\"params\":{\"name\":\"refund\",\"arguments\":{\"invoic" +
            "eId\":\"7\",\"amount\":2}},\"expressions\":[{\"expression\":\"token.sub\",\"value\":\"ada\"},{\"expr" +
            "ession\":\"params.arguments.invoiceId\",\"value\":\"7\"},{\"expression\":\"params.arguments.amount\"" +
            ",\"value\":2},{\"expression\":\"params.name\",\"value\":\"refund\"},{\"expression\":\"'text'\",\"val" +
            "ue\":\"text\"},{\"expression\":\"12\",\"value\":12},{\"expression\":\"true\",\"value\":true},{\"expr" +
            "ession\":\"token.?client_id\",\"absent\":true}],\"refused\":[\"token.client_id\",\"size(token.sub)\"" +
            ",\"token.sub + 'a'\",\"other.x\",\"token\",\"params.arguments.invoiceId.more\"],\"mapping\":{\"net.o" +
            "penid.authzen/coaz-mcp\":{\"evaluation\":{\"subject\":{\"type\":\"identity\",\"id\":\"$token.sub\"}," +
            "\"action\":{\"name\":\"can_refund\"},\"resource\":{\"type\":\"invoice\",\"id\":\"$params.arguments.i" +
            "nvoiceId\"},\"context\":{\"agent\":\"$token.?nothing\",\"amount\":\"$params.arguments.amount\",\"lit" +
            "eral\":\"$$5\"}}}},\"evaluation\":{\"subject\":{\"type\":\"identity\",\"id\":\"ada\"},\"action\":{\"" +
            "name\":\"can_refund\"},\"resource\":{\"type\":\"invoice\",\"id\":\"7\"},\"context\":{\"amount\":2,\"" +
            "literal\":\"$5\"}}}";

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
            var file = Json.object(COAZ);
            var shared = Json.map(file.get("token"));
            for (var one : Json.list(file.get("expressions"))) {
                Map<String, Object> c = Json.map(one);
                var found = cel.evaluate("$" + c.get("expression"), shared, file.get("params"));
                if (Boolean.TRUE.equals(c.get("absent"))) {
                    assertFalse(found.present(), Json.text(c.get("expression")));
                } else {
                    assertEquals(Json.write(c.get("value")), Json.write(found.value()),
                            Json.text(c.get("expression")));
                }
            }
            for (var one : Json.list(file.get("refused"))) {
                String refused = (String) one;
                assertThrows(RuntimeException.class,
                        () -> cel.evaluate("$" + refused, shared, file.get("params")), refused);
            }
        }
    }
}
