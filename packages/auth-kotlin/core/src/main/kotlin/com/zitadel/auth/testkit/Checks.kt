package com.zitadel.auth.testkit

import com.zitadel.auth.failure.ZitadelAuthException
import java.util.UUID

internal object Checks {
    fun check(passed: Boolean, what: String) {
        if (!passed) {
            throw AssertionError(what)
        }
    }

    fun refused(work: () -> Unit, what: String) {
        try {
            work()
        } catch (e: ZitadelAuthException) {
            return
        }
        throw AssertionError(what)
    }

    fun unique(name: String): String = "contract:" + UUID.randomUUID() + ":" + name
}
