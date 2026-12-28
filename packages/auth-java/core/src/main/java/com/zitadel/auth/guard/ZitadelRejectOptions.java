package com.zitadel.auth.guard;

import com.zitadel.auth.dialect.ZitadelExpectation;
import com.zitadel.auth.dialect.ZitadelPrincipalKind;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.proof.ZitadelProofChecker;
import java.util.List;

/** For API routes: no redirect. All members but {@code problemDetails} may be null. */
public record ZitadelRejectOptions(List<ZitadelPrincipalKind> callers, ZitadelExpectation expectation,
        ZitadelResourceUrl proofAddress, List<ZitadelProofChecker> proofs, boolean problemDetails) {
    public static ZitadelRejectOptions none() {
        return new ZitadelRejectOptions(null, null, null, null, false);
    }

    public static ZitadelRejectOptions of(ZitadelExpectation expectation, ZitadelPrincipalKind... callers) {
        return new ZitadelRejectOptions(callers.length == 0 ? null : List.of(callers), expectation, null, null, false);
    }

    boolean api() {
        return callers != null || expectation != null || proofs != null;
    }
}
