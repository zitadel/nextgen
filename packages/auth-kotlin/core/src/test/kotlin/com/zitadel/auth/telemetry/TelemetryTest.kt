package com.zitadel.auth.telemetry

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class TelemetryTest {
    @Test
    fun metricNames() {
        val names =
            listOf(
                ZitadelAttributes.METRIC_DURATION,
                ZitadelAttributes.METRIC_TOKEN_REQUESTS,
                ZitadelAttributes.METRIC_SESSION_RENEWALS,
                ZitadelAttributes.METRIC_GUARD_RESULTS,
                ZitadelAttributes.METRIC_KEYS_FETCHES,
                ZitadelAttributes.METRIC_CACHE_LOOKUPS,
                ZitadelAttributes.METRIC_PROOFS_REPEATED,
            )
        assertEquals(names.size, names.distinct().size)
        assertTrue(names.all { it.startsWith("zitadel.auth.") })
    }
}
