package com.zitadel.auth.testkit

import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.session.ZitadelUserSessionSource
import com.zitadel.auth.testkit.Checks.check

/**
 * The contract of a session source: a request that carries no session gives no session. A source
 * that invents a session from nothing fails with an [AssertionError].
 */
object ZitadelUserSessionSourceContract {
    /** Loads a session from a request with no cookie and checks that the answer is null. */
    fun verify(source: ZitadelUserSessionSource) {
        check(
            source.load(ZitadelHttpRequest.get("https://app.example.com/")) == null,
            "a session from nothing",
        )
    }
}
