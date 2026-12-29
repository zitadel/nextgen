package com.zitadel.auth.port

import com.zitadel.auth.telemetry.ZitadelTelemetry
import java.time.Duration

/**
 * The shared services that every part receives. It holds no secrets. A [Builder] sets the parts
 * that are not the default, and the cache it returns counts its lookups through the telemetry.
 */
data class ZitadelServices(
    val http: ZitadelHttp,
    val clock: ZitadelClock,
    val random: ZitadelRandom,
    val cache: ZitadelCache,
    val locker: ZitadelLocker,
    val timeout: Duration,
    val telemetry: ZitadelTelemetry,
) {
    /**
     * Sets the parts that are not the default. A part that is not set gets its default when [build]
     * runs: the JDK transport, the system clock, a secure random source, an in-memory cache and
     * locker, a timeout of ten seconds, and no telemetry.
     */
    class Builder {
        private var http: ZitadelHttp? = null
        private var clock: ZitadelClock? = null
        private var random: ZitadelRandom? = null
        private var cache: ZitadelCache? = null
        private var locker: ZitadelLocker? = null
        private var timeout: Duration? = null
        private var telemetry: ZitadelTelemetry? = null

        /** Sets the transport. It returns this builder, so that calls can be chained. */
        fun http(value: ZitadelHttp): Builder {
            http = value
            return this
        }

        /** Sets the clock. It returns this builder, so that calls can be chained. */
        fun clock(value: ZitadelClock): Builder {
            clock = value
            return this
        }

        /** Sets the random source. It returns this builder, so that calls can be chained. */
        fun random(value: ZitadelRandom): Builder {
            random = value
            return this
        }

        /** Sets the cache. It returns this builder, so that calls can be chained. */
        fun cache(value: ZitadelCache): Builder {
            cache = value
            return this
        }

        /** Sets the locker. It returns this builder, so that calls can be chained. */
        fun locker(value: ZitadelLocker): Builder {
            locker = value
            return this
        }

        /**
         * Sets the timeout of one exchange. It returns this builder, so that calls can be chained.
         */
        fun timeout(value: Duration): Builder {
            timeout = value
            return this
        }

        /**
         * Sets the telemetry that receives the spans and counters. It returns this builder, so that
         * calls can be chained.
         */
        fun telemetry(value: ZitadelTelemetry): Builder {
            telemetry = value
            return this
        }

        /**
         * The services with every part that was not set replaced by its default. The cache is
         * wrapped so that its lookups are counted by the telemetry. It never throws, because the
         * defaults are always valid.
         */
        fun build(): ZitadelServices {
            val at = clock ?: ZitadelClock.SYSTEM
            val observed = telemetry ?: ZitadelTelemetry.NONE
            val store = cache ?: ZitadelMemoryCache(100_000, at)
            return ZitadelServices(
                http ?: ZitadelJdkHttp(),
                at,
                random ?: ZitadelRandom.secure(),
                ZitadelTelemetry.counted(store, observed),
                locker ?: ZitadelMemoryLocker(),
                timeout ?: Duration.ofSeconds(10),
                observed,
            )
        }
    }

    companion object {
        /** A builder with no part set yet. */
        fun builder(): Builder = Builder()

        /** The services with every part at its default. */
        fun defaults(): ZitadelServices = builder().build()
    }
}
