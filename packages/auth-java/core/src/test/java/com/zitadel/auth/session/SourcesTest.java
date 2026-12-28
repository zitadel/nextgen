package com.zitadel.auth.session;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.testkit.ZitadelFixedClock;

class SourcesTest {
    @Test
    void readsAndWritesTheSharedSessions() {
        for (String file : java.util.List.of("cookie", "resources")) {
            for (var c : Vectors.list(Vectors.file(file).get("payloads"))) {
                if (!"session".equals(c.get("purpose"))) {
                    continue;
                }
                String json = Json.write(c.get("json"));
                var session = ZitadelUserSession.decode(json, new ZitadelFixedClock(Vectors.number(c.get("now"))));
                assertNotNull(session);
                assertEquals(Json.parse(json), Json.parse(session.encode()));
            }
        }
    }
}
