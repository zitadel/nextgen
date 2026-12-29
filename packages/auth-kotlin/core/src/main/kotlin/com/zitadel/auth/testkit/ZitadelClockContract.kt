package com.zitadel.auth.testkit

import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.testkit.Checks.check

/**
 * The contract of a clock: a later reading is never before an earlier one. A clock that goes back
 * fails with an [AssertionError].
 */
object ZitadelClockContract {
    /** Reads the clock twice and checks that the second reading is not before the first. */
    fun verify(clock: ZitadelClock) {
        val first = clock.now()
        check(!clock.now().isBefore(first), "the clock goes back")
    }
}
