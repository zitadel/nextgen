package com.zitadel.auth.authzen;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import java.util.Map;
import com.zitadel.auth.internal.Json;

class ExpressionTest {
    @Test
    void evaluatesTheSharedExpressions() {
        var file = Vectors.file("coaz");
        var token = Vectors.map(file.get("token"));
        var cel = new ZitadelCelSubset();
        for (var one : com.zitadel.auth.Vectors.cases("coaz", "expressions")) {
            Map<String, Object> c = one.map();
            var found = cel.evaluate("$" + c.get("expression"), token, file.get("params"));
            if (Boolean.TRUE.equals(c.get("absent"))) {
                assertFalse(found.present(), Vectors.text(c.get("expression")));
            } else {
                assertEquals(Json.write(c.get("value")), Json.write(found.value()), Vectors.text(c.get("expression")));
            }
            one.passed();
        }
        for (var one : com.zitadel.auth.Vectors.cases("coaz", "refused")) {
            String refused = one.text();
            assertThrows(RuntimeException.class, () -> cel.evaluate("$" + refused, token, file.get("params")), refused);
            one.passed();
        }
    }
}
