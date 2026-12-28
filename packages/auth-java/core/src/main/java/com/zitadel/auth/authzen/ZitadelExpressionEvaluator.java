package com.zitadel.auth.authzen;

import java.util.Map;

/** Reads one mapping expression of a tool. */
public interface ZitadelExpressionEvaluator {
    /** {@code present} is false for a missing optional member. */
    record Found(boolean present, Object value) {
    }

    Found evaluate(String expression, Map<String, Object> token, Object params);
}
