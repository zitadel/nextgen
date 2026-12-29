package com.zitadel.auth.testkit

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.dialect.ZitadelExpectation
import com.zitadel.auth.dialect.ZitadelTokenVerifier
import com.zitadel.auth.testkit.Checks.refused

/**
 * The contract of a token verifier: it accepts its valid token, and it refuses any other text. A
 * verifier that accepts text that is not a token fails with an [AssertionError].
 */
object ZitadelTokenVerifierContract {
    /**
     * Verifies the valid token, which must pass without an error, then a text that is not a token,
     * which must be refused with an authentication error.
     */
    fun verify(
        verifier: ZitadelTokenVerifier,
        valid: ZitadelAccessToken,
        want: ZitadelExpectation,
    ) {
        verifier.verify(valid, want)
        refused(
            { verifier.verify(ZitadelAccessToken.of("not-a-token"), want) },
            "another text passes",
        )
    }
}
