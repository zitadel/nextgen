package com.zitadel.auth.testkit;

import com.zitadel.auth.guard.ZitadelGuard;
import com.zitadel.auth.port.ZitadelHttpRequest;
import static com.zitadel.auth.testkit.Checks.check;

/** A guard has a name and lets no request pass without a caller. */
public final class ZitadelGuardContract {
    private ZitadelGuardContract() {
    }

    public static void verify(ZitadelGuard guard) {
        check(!guard.name().isEmpty(), "no name");
        for (String method : java.util.List.of("GET", "POST")) {
            var result = guard.decide(ZitadelHttpRequest.of(method, "https://app.example.com/private"));
            check(result != null, "no decision");
            check(!(result instanceof com.zitadel.auth.guard.ZitadelProceed), method + " passes without a caller");
        }
    }
}
