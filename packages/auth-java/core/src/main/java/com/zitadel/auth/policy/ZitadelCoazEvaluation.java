package com.zitadel.auth.policy;

import com.zitadel.auth.internal.Json;
import java.util.Map;

/** One question of a COAZ mapping. {@code context} may be null. */
public record ZitadelCoazEvaluation(String action, ZitadelCoazResource resource, Map<String, Object> context) {
    Map<String, Object> toMap() {
        return Json.of("action", Map.of("name", action), "resource",
                Map.of("type", resource.type(), "id", resource.id()), "context", context);
    }
}
