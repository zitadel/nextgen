package com.zitadel.auth.testkit;

import com.zitadel.auth.port.ZitadelClock;
import static com.zitadel.auth.testkit.Checks.check;

/** A clock moves forward. */
public final class ZitadelClockContract {
    private ZitadelClockContract() {
    }

    public static void verify(ZitadelClock clock) {
        var first = clock.now();
        check(first != null && !clock.now().isBefore(first), "the clock goes back");
    }
}
