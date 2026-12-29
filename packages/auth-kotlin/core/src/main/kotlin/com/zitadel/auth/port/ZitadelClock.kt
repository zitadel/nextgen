package com.zitadel.auth.port

import java.time.Instant

/**
 * The current time. Tests replace it to check expiry. The library reads the time only through this
 * interface, so that expiry can be checked without waiting.
 */
fun interface ZitadelClock {
    /** The current instant. It never throws. */
    fun now(): Instant

    companion object {
        /** The clock of the system, which reads [Instant.now]. */
        val SYSTEM: ZitadelClock = ZitadelClock { Instant.now() }
    }
}
