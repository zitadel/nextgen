package com.zitadel.auth.proof

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.port.ZitadelAddOutcome
import com.zitadel.auth.port.ZitadelCache
import com.zitadel.auth.port.ZitadelQuota

/**
 * Remembers the values of proofs, so that each proof works once. A value is stored under its kind
 * and its SHA-256 hash, never as the value itself. A failing cache, or an answer that the cache
 * does not know, is refused with `store_unavailable`, so that a proof is never accepted without its
 * replay being recorded.
 */
class ZitadelReplayGuard(private val cache: ZitadelCache) {

    /**
     * True the first time the value is seen, and false when it was seen before. A failing cache
     * throws `store_unavailable`. The value is kept for [lifeSeconds], and at least one second.
     */
    fun first(kind: String, value: String, lifeSeconds: Long): Boolean =
        first(kind, value, lifeSeconds, null)

    /**
     * As [first]. A [quota] counts the value against an owner: a new value of an owner that is at
     * the limit is refused with `proof_limit_reached`, while a value that was seen before still
     * answers false. A missing quota is a plain replay check.
     */
    fun first(kind: String, value: String, lifeSeconds: Long, quota: ZitadelQuota?): Boolean {
        val key = "zitadel:replay:" + kind + ":" + Bytes.sha256Url(value)
        val life = maxOf(lifeSeconds, 1L)
        if (quota == null) {
            return guarded { cache.addIfAbsent(key, life) }
        }
        val outcome: ZitadelAddOutcome? = guarded {
            cache.addWithinLimit(
                key,
                life,
                ZitadelQuota("zitadel:replay:owner:" + Bytes.sha256Url(quota.owner), quota.limit),
            )
        }
        return when (outcome) {
            ZitadelAddOutcome.ADDED -> true
            ZitadelAddOutcome.PRESENT -> false
            ZitadelAddOutcome.OVER_LIMIT ->
                throw ZitadelAuthException(ZitadelErrorCode.PROOF_LIMIT_REACHED)
            null -> throw ZitadelAuthException(ZitadelErrorCode.STORE_UNAVAILABLE)
        }
    }

    /**
     * Runs the cache call. A failure of the library passes through, and any other runtime failure
     * of the cache is wrapped as `store_unavailable`, so that the caller refuses the proof.
     */
    private inline fun <T> guarded(work: () -> T): T =
        try {
            work()
        } catch (e: ZitadelAuthException) {
            throw e
        } catch (e: RuntimeException) {
            throw ZitadelAuthException(ZitadelErrorCode.STORE_UNAVAILABLE, e)
        }
}
