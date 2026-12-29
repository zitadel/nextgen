package com.zitadel.auth.token

import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.port.ZitadelServices
import java.util.LinkedHashSet
import java.util.concurrent.ConcurrentHashMap

/**
 * The revoked tokens and the cache keys of the sources of one token set. Only the digests of the
 * revoked tokens are kept, the last 10,000 of them, so that no token stays in memory after it is
 * revoked. A cache entry that holds a revoked token is replaced with one that reads as absent.
 */
internal class ZitadelRevocations {
    private val digests = LinkedHashSet<String>()
    val keys: MutableSet<String> = ConcurrentHashMap.newKeySet<String>()

    /**
     * Remembers the digest of the token, and forgets the oldest digest when more than 10,000 are
     * kept.
     */
    @Synchronized
    fun revoke(token: String) {
        digests.add(Bytes.sha256Url(token))
        if (digests.size > MAX_DIGESTS) {
            digests.remove(digests.iterator().next())
        }
    }

    /** Whether the digest of the token was revoked and is still remembered. */
    @Synchronized fun has(token: String): Boolean = digests.contains(Bytes.sha256Url(token))

    companion object {
        private const val MAX_DIGESTS = 10_000

        /**
         * Replaces the cache entry with one that reads as absent, when it holds the token. A cache
         * that fails is ignored and the failure is logged without the token.
         */
        fun forget(services: ZitadelServices, sealer: ZitadelSealer, key: String, token: String) {
            try {
                val sealed = services.cache.get(key)
                val plain = if (sealed == null) null else sealer.open("service-token", sealed)
                val stored = if (plain == null) null else Json.text(Json.`object`(plain)["Token"])
                if (stored != null && Bytes.constantTimeEquals(token, stored)) {
                    services.cache.put(key, "", 1)
                }
            } catch (failure: RuntimeException) {
                System.getLogger(ZitadelRevocations::class.java.name)
                    .log(
                        System.Logger.Level.WARNING,
                        "revoked token was not removed from the cache",
                    )
            }
        }
    }
}
