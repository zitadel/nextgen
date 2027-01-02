package com.zitadel.auth.telemetry;

import com.zitadel.auth.port.ZitadelAddOutcome;
import com.zitadel.auth.port.ZitadelCache;
import com.zitadel.auth.port.ZitadelQuota;
import java.util.Map;
import java.util.function.Function;

/**
 * Receives the spans and counters of the library, for example to send them to OpenTelemetry. No
 * attribute holds a token or a secret.
 */
public interface ZitadelTelemetry {
    ZitadelTelemetry NONE = new ZitadelTelemetry() {
    };

    /** Runs the work in a span. The work may add attributes to the map. */
    default <T> T observe(String span, Map<String, Object> attributes, Function<Map<String, Object>, T> work) {
        return work.apply(attributes);
    }

    default void count(String metric, Map<String, Object> attributes) {
    }

    /** Reports lookups and repeated proofs. Only the kind in the key is read. */
    static ZitadelCache counted(ZitadelCache cache, ZitadelTelemetry telemetry) {
        if (telemetry == NONE) {
            return cache;
        }
        return new ZitadelCache() {
            @Override
            public String get(String key) {
                String value = cache.get(key);
                String[] parts = key.split(":");
                if (parts.length > 1 && parts[0].equals("zitadel")) {
                    telemetry.count(ZitadelAttributes.METRIC_CACHE_LOOKUPS, Map.of(ZitadelAttributes.CACHE_KIND,
                            parts[1], ZitadelAttributes.CACHE_RESULT, value == null ? "miss" : "hit"));
                }
                return value;
            }

            @Override
            public void put(String key, String value, long lifeSeconds) {
                cache.put(key, value, lifeSeconds);
            }

            @Override
            public boolean addIfAbsent(String key, long lifeSeconds) {
                boolean added = cache.addIfAbsent(key, lifeSeconds);
                String[] parts = key.split(":");
                if (!added && parts.length > 2 && parts[1].equals("replay")) {
                    telemetry.count(ZitadelAttributes.METRIC_PROOFS_REPEATED,
                            Map.of(ZitadelAttributes.PROOF_KIND, parts[2]));
                }
                return added;
            }

            @Override
            public ZitadelAddOutcome addWithinLimit(String key, long lifeSeconds, ZitadelQuota quota) {
                ZitadelAddOutcome outcome = cache.addWithinLimit(key, lifeSeconds, quota);
                String[] parts = key.split(":");
                if (outcome == ZitadelAddOutcome.PRESENT && parts.length > 2 && parts[1].equals("replay")) {
                    telemetry.count(ZitadelAttributes.METRIC_PROOFS_REPEATED,
                            Map.of(ZitadelAttributes.PROOF_KIND, parts[2]));
                }
                return outcome;
            }
        };
    }
}
