package com.zitadel.auth.testkit

import com.zitadel.auth.guard.ZitadelGuard
import com.zitadel.auth.guard.ZitadelProceed
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.testkit.Checks.check

/**
 * The contract of a guard: it has a name, and it lets no request pass when the request has no
 * caller. A guard that lets an anonymous GET or POST through fails with an [AssertionError].
 */
object ZitadelGuardContract {
    /**
     * Checks the name, then decides an anonymous GET and an anonymous POST, and checks that neither
     * proceeds.
     */
    fun verify(guard: ZitadelGuard) {
        check(guard.name().isNotEmpty(), "no name")
        for (method in listOf("GET", "POST")) {
            val result =
                guard.decide(ZitadelHttpRequest.of(method, "https://app.example.com/private"))
            check(result !is ZitadelProceed, "$method passes without a caller")
        }
    }
}
