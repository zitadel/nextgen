package com.zitadel.auth.testkit;

import com.zitadel.auth.port.ZitadelClock;
import java.time.Duration;
import java.time.Instant;

/** A clock that moves only when a test moves it. */
public final class ZitadelFixedClock implements ZitadelClock {
    private volatile Instant now;

    public ZitadelFixedClock(long epochSecond) {
        now = Instant.ofEpochSecond(epochSecond);
    }

    @Override
    public Instant now() {
        return now;
    }

    public void advance(Duration by) {
        now = now.plus(by);
    }
}
