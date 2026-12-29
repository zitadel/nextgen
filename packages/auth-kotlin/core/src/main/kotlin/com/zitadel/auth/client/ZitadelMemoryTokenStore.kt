package com.zitadel.auth.client

import com.zitadel.auth.port.ZitadelClock
import java.util.concurrent.ConcurrentHashMap

/**
 * A token store in memory. Everything in it is lost on restart, and a value that has expired is
 * never given out. The clock decides when a value expires, so that a test can move it.
 */
class ZitadelMemoryTokenStore(private val clock: ZitadelClock = ZitadelClock.SYSTEM) :
    ZitadelTokenStore {
    private val entries = ConcurrentHashMap<String, Entry>()

    /** The value under the key while it has not expired, else null. */
    override fun get(key: String): String? = live(entries[key])

    /** Keeps the value under the key until the given number of seconds from now. */
    override fun put(key: String, value: String, lifeSeconds: Long) {
        entries[key] = Entry(value, clock.now().toEpochMilli() + lifeSeconds * 1000)
    }

    /** Removes the value under the key and returns it while it has not expired, else null. */
    override fun take(key: String): String? = live(entries.remove(key))

    private fun live(entry: Entry?): String? =
        if (entry == null || entry.until <= clock.now().toEpochMilli()) null else entry.value

    private class Entry(val value: String, val until: Long) {
        override fun toString(): String = "[redacted]"
    }
}
