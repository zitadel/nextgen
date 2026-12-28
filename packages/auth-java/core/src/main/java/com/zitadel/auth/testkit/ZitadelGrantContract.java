package com.zitadel.auth.testkit;

import com.zitadel.auth.grant.ZitadelGrant;
import static com.zitadel.auth.testkit.Checks.check;

/** A grant names its type, the same every time. */
public final class ZitadelGrantContract {
    private ZitadelGrantContract() {
    }

    public static void verify(ZitadelGrant grant) {
        String type = grant.parameters().get("grant_type");
        check(type != null && !type.isEmpty(), "no grant_type");
        check(type.equals(grant.parameters().get("grant_type")), "it changes");
    }
}
