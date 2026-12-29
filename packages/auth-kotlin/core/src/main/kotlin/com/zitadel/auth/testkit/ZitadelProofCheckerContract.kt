package com.zitadel.auth.testkit

import com.zitadel.auth.jose.ZitadelClaims
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.proof.ZitadelProofChecker
import com.zitadel.auth.testkit.Checks.refused

/**
 * The contract of a proof checker: it accepts a request that carries a valid proof, and it refuses
 * a request that has none. A checker that accepts a request without a proof fails with an
 * [AssertionError].
 */
object ZitadelProofCheckerContract {
    /** Checks the proven request, which must pass, then an unproven GET, which must be refused. */
    fun verify(
        checker: ZitadelProofChecker,
        claims: ZitadelClaims,
        proven: () -> ZitadelHttpRequest,
    ) {
        checker.check(proven(), claims)
        refused(
            { checker.check(ZitadelHttpRequest.get("https://api.example.com/"), claims) },
            "a request without a proof passes",
        )
    }
}
