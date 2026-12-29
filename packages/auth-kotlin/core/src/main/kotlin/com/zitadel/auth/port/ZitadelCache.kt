package com.zitadel.auth.port

/**
 * Short-lived values with an expiry for each entry. [addIfAbsent] and [addWithinLimit] are atomic.
 * Safe for parallel use.
 */
interface ZitadelCache {
    /** The value that is stored under the key and has not expired, or null when there is none. */
    fun get(key: String): String?

    /**
     * Stores the value under the key for [lifeSeconds], replacing any value that the key held. The
     * value expires with its life.
     */
    fun put(key: String, value: String, lifeSeconds: Long)

    /**
     * Adds the key for [lifeSeconds] if it is absent, and answers true when it added it. A key that
     * is present answers false, so that a used proof is refused a second time.
     */
    fun addIfAbsent(key: String, lifeSeconds: Long): Boolean

    /**
     * Adds the key if it is absent and its owner holds fewer unexpired keys than the limit. The
     * checks and the add are one atomic step over all servers that share the cache. A key that is
     * present answers [ZitadelAddOutcome.PRESENT], also at the limit. An unexpired key is never
     * removed to make room.
     */
    fun addWithinLimit(key: String, lifeSeconds: Long, quota: ZitadelQuota): ZitadelAddOutcome
}
