package com.zitadel.auth.port

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode

/**
 * A cache in memory, for one process. When it is full, [put] drops the oldest value, and
 * [addIfAbsent] and [addWithinLimit] refuse with the store failure `store_unavailable`, so that a
 * used proof is never forgotten early. Keep `maxEntries` well above the limit of one owner. Every
 * method is synchronized on the instance.
 */
class ZitadelMemoryCache(
    private val maxEntries: Int,
    private val clock: ZitadelClock,
) : ZitadelCache {
    private class Entry(val value: String, val until: Long, val marker: Boolean, val owner: String?)

    /** The keys of one owner, and the earliest time at which one of them can expire. */
    private class Owned {
        val keys: MutableSet<String> = LinkedHashSet()
        var soonest: Long = Long.MAX_VALUE
    }

    private val entries = LinkedHashMap<String, Entry>()
    private val owners = HashMap<String, Owned>()

    init {
        if (maxEntries < 1) {
            throw ZitadelAuthException.config("maxEntries")
        }
    }

    /** A cache of 100 000 entries that reads the system clock. */
    constructor() : this(100_000, ZitadelClock.SYSTEM)

    /** The value that is stored under the key and has not expired, or null when there is none. */
    @Synchronized override fun get(key: String): String? = live(key)?.value

    /**
     * Stores the value under the key for [lifeSeconds]. A key that is already stored is replaced.
     * When the cache is full, the oldest value is dropped; when only markers are left, the store
     * failure is thrown.
     */
    @Synchronized
    override fun put(key: String, value: String, lifeSeconds: Long) {
        delete(key)
        sweep()
        if (entries.size >= maxEntries) {
            evictValue()
        }
        entries[key] = Entry(value, until(lifeSeconds), false, null)
    }

    /**
     * Adds the key for [lifeSeconds] if it is absent, and answers true when it added it. A full
     * cache throws the store failure.
     */
    @Synchronized
    override fun addIfAbsent(key: String, lifeSeconds: Long): Boolean {
        if (live(key) != null) {
            return false
        }
        mark(key, lifeSeconds, null)
        return true
    }

    /**
     * Adds the key if it is absent and its owner holds fewer unexpired keys than the limit of the
     * quota. A key that is present answers [ZitadelAddOutcome.PRESENT], also at the limit. A full
     * cache throws the store failure.
     */
    @Synchronized
    override fun addWithinLimit(
        key: String,
        lifeSeconds: Long,
        quota: ZitadelQuota,
    ): ZitadelAddOutcome {
        if (live(key) != null) {
            return ZitadelAddOutcome.PRESENT
        }
        if (held(quota) >= quota.limit) {
            return ZitadelAddOutcome.OVER_LIMIT
        }
        mark(key, lifeSeconds, quota.owner)
        return ZitadelAddOutcome.ADDED
    }

    /**
     * Stores a marker for the key, and counts it against the owner when it has one. A full cache
     * throws the store failure.
     */
    private fun mark(key: String, lifeSeconds: Long, owner: String?) {
        sweep()
        if (entries.size >= maxEntries) {
            throw ZitadelAuthException(ZitadelErrorCode.STORE_UNAVAILABLE)
        }
        val expiry = until(lifeSeconds)
        entries[key] = Entry("", expiry, true, owner)
        if (owner != null) {
            val owned = owners.getOrPut(owner) { Owned() }
            owned.keys.add(key)
            owned.soonest = minOf(owned.soonest, expiry)
        }
    }

    /**
     * The unexpired keys of the owner. They are read one by one only when the limit is reached and
     * one of them can have expired.
     */
    private fun held(quota: ZitadelQuota): Int {
        val owned = owners[quota.owner] ?: return 0
        if (owned.keys.size >= quota.limit && owned.soonest <= clock.now().toEpochMilli()) {
            var soonest = Long.MAX_VALUE
            for (key in owned.keys.toList()) {
                val entry = live(key)
                if (entry != null) {
                    soonest = minOf(soonest, entry.until)
                }
            }
            owned.soonest = soonest
        }
        return owned.keys.size
    }

    /** Drops an entry, also from the keys of its owner. */
    private fun delete(key: String) {
        val entry = entries.remove(key) ?: return
        val owner = entry.owner ?: return
        val owned = owners[owner] ?: return
        owned.keys.remove(key)
        if (owned.keys.isEmpty()) {
            owners.remove(owner)
        }
    }

    private fun until(lifeSeconds: Long): Long = clock.now().toEpochMilli() + lifeSeconds * 1000

    /**
     * The entry of the key when it has not expired. An expired entry is dropped and reads as
     * absent.
     */
    private fun live(key: String): Entry? {
        val entry = entries[key] ?: return null
        if (entry.until <= clock.now().toEpochMilli()) {
            delete(key)
            return null
        }
        return entry
    }

    /**
     * Drops the oldest value that [put] stored. A marker is never dropped early, so when only
     * markers are left the store failure is thrown.
     */
    private fun evictValue() {
        val oldest =
            entries.entries.firstOrNull { !it.value.marker }
                ?: throw ZitadelAuthException(ZitadelErrorCode.STORE_UNAVAILABLE)
        delete(oldest.key)
    }

    /**
     * Drops every expired entry, but only when the cache is full, so that an ordinary write does
     * not scan it.
     */
    private fun sweep() {
        if (entries.size >= maxEntries) {
            val now = clock.now().toEpochMilli()
            entries.filterValues { it.until <= now }.keys.toList().forEach { delete(it) }
        }
    }
}
