package com.zitadel.auth.telemetry

import com.zitadel.auth.port.ZitadelAddOutcome
import com.zitadel.auth.port.ZitadelCache
import com.zitadel.auth.port.ZitadelQuota

/**
 * Receives the spans and the counters of the library, for example to send them to OpenTelemetry.
 * The default methods record nothing, so an implementation overrides only what it needs. No
 * attribute holds a token or a secret, and the library never puts one there.
 */
interface ZitadelTelemetry {

    /**
     * Runs the work inside a span with the given name. The work receives the attribute map and may
     * add attributes to it while it runs. The default runs the work without a span.
     */
    fun <T> observe(
        span: String,
        attributes: MutableMap<String, Any>,
        work: (MutableMap<String, Any>) -> T,
    ): T = work(attributes)

    /** Adds one to the counter with the given name. The default counts nothing. */
    fun count(metric: String, attributes: Map<String, Any>) {}

    companion object {
        /** The telemetry that records nothing. A cache wrapped with it is the cache itself. */
        val NONE: ZitadelTelemetry = object : ZitadelTelemetry {}

        /**
         * Wraps a cache so that each lookup of a `zitadel:<kind>:...` key counts a hit or a miss,
         * and each repeated proof of a `zitadel:replay:<kind>:...` key counts a repeat. Only the
         * kind in the key is read and reported, never the key or the value. With [NONE] the cache
         * is returned unchanged.
         */
        fun counted(cache: ZitadelCache, telemetry: ZitadelTelemetry): ZitadelCache {
            if (telemetry === NONE) {
                return cache
            }
            return object : ZitadelCache {
                override fun get(key: String): String? {
                    val value = cache.get(key)
                    val parts = keyParts(key)
                    if (parts.size > 1 && parts[0] == "zitadel") {
                        telemetry.count(
                            ZitadelAttributes.METRIC_CACHE_LOOKUPS,
                            mapOf(
                                ZitadelAttributes.CACHE_KIND to parts[1],
                                ZitadelAttributes.CACHE_RESULT to
                                    (if (value == null) "miss" else "hit"),
                            ),
                        )
                    }
                    return value
                }

                override fun put(key: String, value: String, lifeSeconds: Long) {
                    cache.put(key, value, lifeSeconds)
                }

                override fun addIfAbsent(key: String, lifeSeconds: Long): Boolean {
                    val added = cache.addIfAbsent(key, lifeSeconds)
                    val parts = keyParts(key)
                    if (!added && parts.size > 2 && parts[1] == "replay") {
                        telemetry.count(
                            ZitadelAttributes.METRIC_PROOFS_REPEATED,
                            mapOf(ZitadelAttributes.PROOF_KIND to parts[2]),
                        )
                    }
                    return added
                }

                override fun addWithinLimit(
                    key: String,
                    lifeSeconds: Long,
                    quota: ZitadelQuota,
                ): ZitadelAddOutcome {
                    val outcome = cache.addWithinLimit(key, lifeSeconds, quota)
                    val parts = keyParts(key)
                    if (
                        outcome == ZitadelAddOutcome.PRESENT &&
                            parts.size > 2 &&
                            parts[1] == "replay"
                    ) {
                        telemetry.count(
                            ZitadelAttributes.METRIC_PROOFS_REPEATED,
                            mapOf(ZitadelAttributes.PROOF_KIND to parts[2]),
                        )
                    }
                    return outcome
                }
            }
        }

        private fun keyParts(key: String): List<String> =
            key.split(":").dropLastWhile { it.isEmpty() }
    }
}
