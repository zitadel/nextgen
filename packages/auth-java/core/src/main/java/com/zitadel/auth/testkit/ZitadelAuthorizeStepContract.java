package com.zitadel.auth.testkit;

import com.zitadel.auth.authorize.ZitadelAuthorizeRequest;
import com.zitadel.auth.authorize.ZitadelAuthorizeStep;
import com.zitadel.auth.internal.Params;
import static com.zitadel.auth.testkit.Checks.check;

/** A step keeps the parameters that are there. */
public final class ZitadelAuthorizeStepContract {
    private ZitadelAuthorizeStepContract() {
    }

    public static void verify(ZitadelAuthorizeStep step) {
        Params params = Params.of("client_id", "app");
        var out = step.prepare(new ZitadelAuthorizeRequest(params, null, null, null));
        check("app".equals(out.params().get("client_id")), "a parameter is lost");
        check(params.names().size() == 1, "the input is changed");
    }
}
