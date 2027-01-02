package com.zitadel.auth.testkit

import com.zitadel.auth.port.ZitadelClock
import java.time.Duration
import java.time.Instant

/**
 * A clock that moves only when a test moves it with [advance]. It starts at the given epoch second,
 * so the tests of token times and expiry are repeatable. It is safe to read from several threads.
 */
class ZitadelFixedClock(epochSecond: Long) : ZitadelClock {
    @Volatile private var current: Instant = Instant.ofEpochSecond(epochSecond)

    /** The instant that the clock shows now. It does not move on its own. */
    override fun now(): Instant = current

    /** Moves the clock forward by the given duration. Later reads of [now] show the new instant. */
    fun advance(by: Duration) {
        current = current.plus(by)
    }
}
