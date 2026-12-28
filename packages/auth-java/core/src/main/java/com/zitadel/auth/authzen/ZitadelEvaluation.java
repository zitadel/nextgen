package com.zitadel.auth.authzen;

import java.util.Map;

public record ZitadelEvaluation(ZitadelEntity subject, String action, ZitadelEntity resource,
        Map<String, Object> context) {
}
