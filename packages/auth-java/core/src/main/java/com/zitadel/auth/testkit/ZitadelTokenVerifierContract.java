package com.zitadel.auth.testkit;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.dialect.ZitadelExpectation;
import com.zitadel.auth.dialect.ZitadelTokenVerifier;
import static com.zitadel.auth.testkit.Checks.*;

/** A verifier accepts its token and no other one. */
public final class ZitadelTokenVerifierContract {
    private ZitadelTokenVerifierContract() {
    }

    public static void verify(ZitadelTokenVerifier verifier, ZitadelAccessToken valid, ZitadelExpectation want) {
        check(verifier.verify(valid, want) != null, "a valid token is refused");
        refused(() -> verifier.verify(ZitadelAccessToken.of("not-a-token"), want), "another text passes");
    }
}
