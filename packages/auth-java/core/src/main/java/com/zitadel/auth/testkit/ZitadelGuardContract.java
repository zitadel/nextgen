package com.zitadel.auth.testkit;

import com.zitadel.auth.guard.ZitadelGuard;
import com.zitadel.auth.port.ZitadelHttpRequest;
import static com.zitadel.auth.testkit.Checks.check;

/** A guard decides without a session and has a name. */
public final class ZitadelGuardContract {
    private ZitadelGuardContract() {
    }

    public static void verify(ZitadelGuard guard) {
        check(!guard.name().isEmpty(), "no name");
        check(guard.decide(ZitadelHttpRequest.get("https://app.example.com/")) != null, "no decision");
    }
}
