package com.zitadel.auth.client

import com.zitadel.auth.port.ZitadelClock
import java.util.HashMap
import java.util.LinkedHashMap
import java.util.LinkedHashSet

/**
 * A token store in memory. Everything in it is lost on restart, and a value that has expired is
 * never given out. The clock decides when a value expires, so that a test can move it.
 *
 * The store keeps at most 100 values per owner and 100000 in total. When a limit is reached, the
 * oldest value is dropped: first the oldest of the owner, then the oldest of the store. Values put
 * without an owner count only toward the total.
 */
class ZitadelMemoryTokenStore(private val clock: ZitadelClock = ZitadelClock.SYSTEM) :
    ZitadelTokenStore {
    private val entries = LinkedHashMap<String, Entry>()
    private val byOwner = HashMap<String, LinkedHashSet<String>>()

    /** The value under the key while it has not expired, else null. */
    @Synchronized
    override fun get(key: String): String? {
        val entry = entries[key] ?: return null
        if (entry.until <= clock.now().toEpochMilli()) {
            remove(key)
            return null
        }
        return entry.value
    }

    /** Keeps the value under the key until the given number of seconds from now. */
    override fun put(key: String, value: String, lifeSeconds: Long) {
        store(null, key, value, lifeSeconds)
    }

    /** Keeps the value under the key for the owner, dropping the oldest values past the limits. */
    override fun putOwned(owner: String, key: String, value: String, lifeSeconds: Long) {
        store(owner, key, value, lifeSeconds)
    }

    /** Removes the value under the key and returns it while it has not expired, else null. */
    @Synchronized
    override fun take(key: String): String? {
        val value = get(key)
        remove(key)
        return value
    }

    @Synchronized
    private fun store(owner: String?, key: String, value: String, lifeSeconds: Long) {
        remove(key)
        if (owner != null) {
            val owned = byOwner[owner]
            if (owned != null && owned.size >= MAX_PER_OWNER) {
                remove(owned.first())
            }
        }
        while (entries.size >= MAX_TOTAL) {
            remove(entries.keys.first())
        }
        entries[key] = Entry(value, clock.now().toEpochMilli() + lifeSeconds * 1000, owner)
        if (owner != null) {
            byOwner.getOrPut(owner) { LinkedHashSet() }.add(key)
        }
    }

    private fun remove(key: String) {
        val entry = entries.remove(key) ?: return
        val owner = entry.owner ?: return
        val owned = byOwner[owner] ?: return
        owned.remove(key)
        if (owned.isEmpty()) {
            byOwner.remove(owner)
        }
    }

    private class Entry(val value: String, val until: Long, val owner: String?) {
        override fun toString(): String = "[redacted]"
    }

    private companion object {
        const val MAX_PER_OWNER = 100
        const val MAX_TOTAL = 100_000
    }
}
