package com.zitadel.auth.testkit

import com.zitadel.auth.port.ZitadelAddOutcome
import com.zitadel.auth.port.ZitadelCache
import com.zitadel.auth.port.ZitadelQuota
import com.zitadel.auth.testkit.Checks.check
import com.zitadel.auth.testkit.Checks.unique
import java.util.stream.IntStream

/**
 * The contract of a cache: every cache of the library passes it. It checks plain values, their
 * expiry, a single winner of a parallel add, the per-owner limits and the expiry of a counted key.
 * A broken cache fails with an [AssertionError].
 */
object ZitadelCacheContract {
    /**
     * Runs every check against the cache. It sleeps for about three seconds in total, because
     * values must expire in the real time of the cache.
     */
    fun verify(cache: ZitadelCache) {
        check(cache.get(unique("missing")) == null, "a missing key")
        val key = unique("value")
        cache.put(key, "v", 1)
        check("v" == cache.get(key), "the value is lost")
        Thread.sleep(1100)
        check(cache.get(key) == null, "the value does not expire")
        val add = unique("add")
        check(
            IntStream.range(0, 1000).parallel().filter { cache.addIfAbsent(add, 60) }.count() == 1L,
            "not exactly one add won",
        )
        limits(cache)
        expiry(cache)
    }

    private fun limits(cache: ZitadelCache) {
        val many = ZitadelQuota(unique("owner"), 10)
        val outcomes =
            IntStream.range(0, 100)
                .parallel()
                .mapToObj { cache.addWithinLimit(unique("key"), 60, many) }
                .toList()
        check(outcomes.count { it == ZitadelAddOutcome.ADDED } == 10, "not exactly the limit")
        check(outcomes.count { it == ZitadelAddOutcome.OVER_LIMIT } == 90, "not over the limit")
        val key = unique("key")
        val one = ZitadelQuota(unique("owner"), 1)
        check(cache.addWithinLimit(key, 60, one) == ZitadelAddOutcome.ADDED, "not added")
        check(
            cache.addWithinLimit(key, 60, one) == ZitadelAddOutcome.PRESENT,
            "a repeat is not found",
        )
        check(
            cache.addWithinLimit(unique("key"), 60, one) == ZitadelAddOutcome.OVER_LIMIT,
            "the limit does not hold",
        )
        check(
            cache.addWithinLimit(key, 60, one) == ZitadelAddOutcome.PRESENT,
            "a used key was removed",
        )
        val other = ZitadelQuota(unique("owner"), 1)
        check(
            cache.addWithinLimit(unique("key"), 60, other) == ZitadelAddOutcome.ADDED,
            "another owner is refused",
        )
    }

    private fun expiry(cache: ZitadelCache) {
        val quota = ZitadelQuota(unique("owner"), 1)
        cache.addWithinLimit(unique("key"), 1, quota)
        Thread.sleep(1100)
        check(cache.addWithinLimit(unique("key"), 1, quota) == ZitadelAddOutcome.ADDED, "no room")
    }
}
