package com.zitadel.auth.telemetry;

import static org.junit.jupiter.api.Assertions.*;
import org.junit.jupiter.api.Test;
import java.util.List;

class TelemetryTest {
    @Test
    void namesSevenDifferentMetricsOfTheLibrary() {
        var names = List.of(ZitadelAttributes.METRIC_DURATION, ZitadelAttributes.METRIC_TOKEN_REQUESTS,
                ZitadelAttributes.METRIC_SESSION_RENEWALS, ZitadelAttributes.METRIC_GUARD_RESULTS,
                ZitadelAttributes.METRIC_KEYS_FETCHES, ZitadelAttributes.METRIC_CACHE_LOOKUPS,
                ZitadelAttributes.METRIC_PROOFS_REPEATED);
        assertEquals(7, names.size());
        assertEquals(names.size(), names.stream().distinct().count());
        assertTrue(names.stream().allMatch(name -> name.startsWith("zitadel.auth.")));
    }
}
