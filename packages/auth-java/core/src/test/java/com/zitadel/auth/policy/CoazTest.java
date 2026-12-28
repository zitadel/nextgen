package com.zitadel.auth.policy;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.authzen.ZitadelCelSubset;
import com.zitadel.auth.internal.Json;
import java.util.List;

class CoazTest {
    @Test
    void fillsTheSharedMapping() {
        var file = Vectors.file("coaz");
        var mapping = Vectors.map(Vectors.map(file.get("mapping")).get(ZitadelPolicy.COAZ_KEY));
        var evaluation = Vectors.map(mapping.get("evaluation"));
        var filled = Coaz.fill(evaluation, Vectors.map(file.get("token")), file.get("params"), new ZitadelCelSubset());
        var want = Vectors.map(file.get("evaluation"));
        assertEquals(Vectors.map(want.get("subject")).get("id"), filled.subject().id());
        assertEquals(Vectors.map(want.get("action")).get("name"), filled.action());
        assertEquals(Vectors.map(want.get("resource")).get("id"), filled.resource().id());
        assertEquals(Json.parse(Json.write(want.get("context"))), Json.parse(Json.write(filled.context())));
    }
}
