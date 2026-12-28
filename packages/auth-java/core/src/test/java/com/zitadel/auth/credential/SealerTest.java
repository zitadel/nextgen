package com.zitadel.auth.credential;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import java.util.Map;
import com.zitadel.auth.internal.Json;
import java.util.List;

class SealerTest {
    private static ZitadelSealer sealer(Object secret) {
        return new ZitadelSealer(List.of(ZitadelSecret.of(Vectors.text(secret))));
    }

    @Test
    void opensTheSharedValues() {
        var file = Vectors.file("cookie");
        ZitadelSealer sealer = sealer(file.get("secret"));
        for (var one : com.zitadel.auth.Vectors.cases("cookie", "cases")) {
            Map<String, Object> c = one.map();
            assertEquals(c.get("plaintext"), sealer.open(Vectors.text(c.get("purpose")), Vectors.text(c.get("sealed"))));
            one.passed();
        }
        for (var name : List.of("cookie", "resources")) {
            var payloads = Vectors.file(name);
            for (var one : Vectors.cases(name, "payloads")) {
                var c = one.map();
                String plain = sealer(payloads.get("secret")).open(Vectors.text(c.get("purpose")),
                        Vectors.text(c.get("sealed")));
                assertEquals(Json.parse(Json.write(c.get("json"))), Json.parse(plain), Vectors.text(c.get("name")));
                one.passed();
            }
        }
    }
}
