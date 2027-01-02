package com.zitadel.auth.testkit;

import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.proof.ZitadelProofChecker;
import java.util.function.Supplier;
import static com.zitadel.auth.testkit.Checks.*;

/** A checker accepts only a valid proof. */
public final class ZitadelProofCheckerContract {
    private ZitadelProofCheckerContract() {
    }

    public static void verify(ZitadelProofChecker checker, ZitadelClaims claims, Supplier<ZitadelHttpRequest> proven) {
        checker.check(proven.get(), claims);
        refused(() -> checker.check(ZitadelHttpRequest.get("https://api.example.com/"), claims),
                "a request without a proof passes");
    }
}
