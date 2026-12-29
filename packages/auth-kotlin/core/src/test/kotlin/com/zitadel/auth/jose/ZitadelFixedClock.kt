package com.zitadel.auth.jose

import com.zitadel.auth.port.ZitadelClock
import java.time.Duration
import java.time.Instant

/**
 * A clock that moves only when a test moves it, so that expiry is checked without waiting. It is a
 * test fixture of the jose package and holds no state of the library.
 */
class ZitadelFixedClock(epochSecond: Long) : ZitadelClock {
    @Volatile private var current: Instant = Instant.ofEpochSecond(epochSecond)

    override fun now(): Instant = current

    /** Moves the clock forward by the duration. */
    fun advance(by: Duration) {
        current = current.plus(by)
    }
}
