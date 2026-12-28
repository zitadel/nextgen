package com.zitadel.auth.failure;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.internal.Json;
import java.util.Arrays;
import java.util.List;

class FailureTest {
    @Test
    void listsTheSharedCodes() {
        var shared = Vectors.list(Vectors.file("errors").get("codes"));
        assertEquals(shared.size(), ZitadelErrorCode.values().length);
        for (var c : shared) {
            var code = Arrays.stream(ZitadelErrorCode.values()).filter(v -> v.wire().equals(c.get("code")))
                    .findFirst().orElseThrow();
            assertEquals(Vectors.number(c.get("httpStatus")), code.httpStatus(), code.wire());
            assertEquals(c.get("temporary"), code.temporary(), code.wire());
        }
    }

    @Test
    void buildsAndReadsTheSharedChallenges() {
        var file = Vectors.file("challenge");
        for (var c : Vectors.list(file.get("build"))) {
            assertEquals(c.get("header"), challenge(Vectors.map(c.get("challenge"))).toString());
        }
        for (var c : Vectors.list(file.get("read"))) {
            var parsed = ZitadelChallenge.parse(Json.texts(c.get("headers")).toArray(String[]::new));
            if (Boolean.TRUE.equals(c.get("found"))) {
                var want = challenge(Vectors.map(c.get("challenge")));
                assertEquals(want.error(), parsed.error());
                assertEquals(want.errorDescription(), parsed.errorDescription());
                assertEquals(want.resourceMetadata(), parsed.resourceMetadata());
                assertEquals(want.scope() == null ? List.of() : want.scope(),
                        parsed.scope() == null ? List.of() : parsed.scope());
            } else {
                assertNull(parsed);
            }
        }
    }

    private static ZitadelChallenge challenge(java.util.Map<String, Object> fields) {
        var builder = ZitadelChallenge.builder().error(Vectors.text(fields.get("error")))
                .errorDescription(Vectors.text(fields.get("errorDescription")))
                .resourceMetadata(Vectors.text(fields.get("resourceMetadata")));
        if (fields.get("scope") != null) {
            builder.scope(Json.texts(fields.get("scope")));
        }
        if (fields.get("acrValues") != null) {
            builder.acrValues(Json.texts(fields.get("acrValues")));
        }
        if (fields.get("maxAgeSeconds") != null) {
            builder.maxAgeSeconds(Vectors.number(fields.get("maxAgeSeconds")));
        }
        return builder.build();
    }
}
