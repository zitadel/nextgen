package com.zitadel.auth.internal

import com.zitadel.auth.failure.ZitadelAuthException

/**
 * Warnings on the logger `zitadel.auth`. A failure of the library logs its message, which holds the
 * code and the configuration field and nothing else. Any other failure logs the word `unknown`. It
 * is not part of the public API.
 */
object Warnings {
    private val LOG = System.getLogger("zitadel.auth")

    /**
     * Logs the code and the configuration field of the failure, and nothing else of it. It never
     * throws, so that a failure that is being reported is not replaced by a logging failure.
     */
    fun warn(failure: Throwable) {
        LOG.log(
            System.Logger.Level.WARNING,
            if (failure is ZitadelAuthException) failure.message else "unknown",
        )
    }
}
