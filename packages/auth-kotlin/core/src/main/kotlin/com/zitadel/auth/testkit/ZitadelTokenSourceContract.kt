package com.zitadel.auth.testkit

import com.zitadel.auth.testkit.Checks.check
import com.zitadel.auth.token.ZitadelTokenSource

/**
 * The contract of a token source: it gives a non-empty access token. A source that gives an empty
 * token fails with an [AssertionError].
 */
object ZitadelTokenSourceContract {
    /** Reads the token of the source and checks that its value is not empty. */
    fun verify(source: ZitadelTokenSource) {
        check(source.token().reveal().isNotEmpty(), "no token")
    }
}
