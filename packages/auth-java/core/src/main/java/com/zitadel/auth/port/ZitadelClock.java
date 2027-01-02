package com.zitadel.auth.port;

import java.time.Instant;

/** The current time. Tests replace it to check expiry. */
@FunctionalInterface
public interface ZitadelClock {
    ZitadelClock SYSTEM = Instant::now;

    Instant now();
}
