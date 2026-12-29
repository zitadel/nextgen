package com.zitadel.auth.port;

import com.zitadel.auth.telemetry.ZitadelTelemetry;
import java.time.Duration;

/** The shared services that every part receives. It holds no secrets. */
public record ZitadelServices(ZitadelHttpClient http, ZitadelClock clock, ZitadelRandom random, ZitadelCache cache,
        ZitadelLocker locker, Duration timeout, ZitadelTelemetry telemetry) {

    public static Builder builder() {
        return new Builder();
    }

    public static ZitadelServices defaults() {
        return builder().build();
    }

    /** Sets the parts that are not the default. */
    public static final class Builder {
        private ZitadelHttpClient http;
        private ZitadelClock clock;
        private ZitadelRandom random;
        private ZitadelCache cache;
        private ZitadelLocker locker;
        private Duration timeout;
        private ZitadelTelemetry telemetry;

        public Builder http(ZitadelHttpClient value) { http = value; return this; }
        public Builder clock(ZitadelClock value) { clock = value; return this; }
        public Builder random(ZitadelRandom value) { random = value; return this; }
        public Builder cache(ZitadelCache value) { cache = value; return this; }
        public Builder locker(ZitadelLocker value) { locker = value; return this; }
        public Builder timeout(Duration value) { timeout = value; return this; }
        public Builder telemetry(ZitadelTelemetry value) { telemetry = value; return this; }

        public ZitadelServices build() {
            ZitadelClock at = clock == null ? ZitadelClock.SYSTEM : clock;
            ZitadelTelemetry observed = telemetry == null ? ZitadelTelemetry.NONE : telemetry;
            ZitadelCache store = cache == null ? new ZitadelMemoryCache(100_000, at) : cache;
            return new ZitadelServices(http == null ? new ZitadelJdkHttp() : http, at,
                    random == null ? ZitadelRandom.secure() : random, ZitadelTelemetry.counted(store, observed),
                    locker == null ? new ZitadelMemoryLocker() : locker,
                    timeout == null ? Duration.ofSeconds(10) : timeout, observed);
        }
    }
}
