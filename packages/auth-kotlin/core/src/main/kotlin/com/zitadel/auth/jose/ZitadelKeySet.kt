package com.zitadel.auth.jose

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.identifier.ZitadelKeyId
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.KeyHandover
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelServices
import com.zitadel.auth.telemetry.ZitadelAttributes
import java.io.IOException
import java.net.URI
import java.util.concurrent.CancellationException
import java.util.concurrent.locks.ReentrantLock

/**
 * The keys of a `jwks_uri`. They are read again after ten minutes, or at once for a key ID that is
 * not held, at most once in 30 seconds, and a set that was read is shared through the cache for 24
 * hours. A known key never waits for a fetch that another request is making. A fetch that gives no
 * usable key keeps the keys that are held, and a first load that gives none throws
 * `server_unavailable`.
 */
class ZitadelKeySet(
    private val url: String,
    private val services: ZitadelServices,
) {
    @Volatile private var held: List<ZitadelPublicKey> = emptyList()

    @Volatile private var readAt: Long? = null

    @Volatile private var fetchedAt: Long = 0L

    private var triedAt: Long? = null

    private var failed: ZitadelAuthException? = null

    private val lock = ReentrantLock()

    /**
     * The keys that the set holds for the key ID, after a read when the set is stale or the key ID
     * is unknown. A null key ID returns the held keys. A set that cannot be read throws
     * `server_unavailable` when it holds no key.
     */
    fun keys(keyId: String?): List<ZitadelPublicKey> {
        val current = held
        val at = readAt
        val known = current.isNotEmpty() && has(current, keyId) && !expired()
        if (known && at != null && services.clock.now().toEpochMilli() - at <= TEN_MINUTES_MILLIS) {
            return current
        }
        if (known) {
            if (!lock.tryLock()) {
                return current
            }
        } else {
            lock.lock()
        }
        try {
            return refreshed(keyId)
        } finally {
            lock.unlock()
        }
    }

    private fun refreshed(keyId: String?): List<ZitadelPublicKey> {
        val now = services.clock.now().toEpochMilli()
        if (held.isNotEmpty() && expired()) {
            held = emptyList()
            readAt = null
            triedAt = null
        }
        val stale = readAt == null || now - (readAt ?: 0L) > TEN_MINUTES_MILLIS
        val unknown = keyId != null && !has(keyId)
        val tried = triedAt
        if ((stale || unknown) && (tried == null || now - tried > RETRY_MILLIS)) {
            triedAt = now
            val reason = if (held.isEmpty()) "start" else if (unknown) "unknown_key" else "refresh"
            try {
                services.telemetry.observe(
                    ZitadelAttributes.SPAN_KEYS_FETCH,
                    linkedMapOf<String, Any>(ZitadelAttributes.KEYS_REASON to reason),
                ) { _ ->
                    read(now, keyId)
                }
            } catch (e: ZitadelAuthException) {
                if (held.isEmpty()) {
                    throw e
                }
            }
        }
        if (held.isEmpty()) {
            throw ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE)
        }
        val error = failed
        if (error != null && !has(keyId)) {
            throw error
        }
        return held
    }

    private fun expired(): Boolean =
        services.clock.now().toEpochMilli() - fetchedAt >= MAX_AGE_MILLIS

    private fun has(keyId: String?): Boolean = has(held, keyId)

    private fun has(keys: List<ZitadelPublicKey>, keyId: String?): Boolean =
        keyId == null || keys.any { it.keyId != null && it.keyId.value == keyId }

    private fun read(now: Long, keyId: String?) {
        val key = "zitadel:keys:" + url
        try {
            if (held.isEmpty() && readAt == null) {
                val stored: String? =
                    try {
                        services.cache.get(key)
                    } catch (e: CancellationException) {
                        triedAt = null
                        throw e
                    } catch (ignored: RuntimeException) {
                        null
                    }
                val at = if (stored == null) now else storedFetchTime(stored, now)
                held =
                    if (stored == null || now - at >= MAX_AGE_MILLIS) emptyList()
                    else publicKeys(stored)
                fetchedAt = at
                if (held.isNotEmpty() && has(keyId)) {
                    readAt = now
                    triedAt = null
                    return
                }
            }
            val response =
                services.http.send(
                    ZitadelHttpRequest(
                        "GET",
                        URI.create(url),
                        mapOf("accept" to listOf("application/json")),
                        null,
                    ),
                    services.timeout,
                )
            if (!response.ok()) {
                throw IOException("status " + response.status)
            }
            val text = withoutByteOrderMark(response.text())
            val keys = publicKeys(text)
            if (keys.isEmpty()) {
                throw IOException("no usable signing key")
            }
            held = keys
            readAt = now
            fetchedAt = now
            failed = null
            try {
                val stamped = LinkedHashMap<String, Any?>(Json.`object`(text))
                stamped["fetched"] = now / 1000
                services.cache.put(key, Json.write(stamped), 86_400L)
            } catch (e: CancellationException) {
                triedAt = null
                throw e
            } catch (ignored: RuntimeException) {}
        } catch (e: IOException) {
            fail(e)
        } catch (e: IllegalArgumentException) {
            fail(e)
        }
    }

    private fun fail(cause: Exception): Nothing {
        val error = ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, cause)
        failed = error
        if (held.isEmpty()) {
            triedAt = null
        }
        throw error
    }

    private fun storedFetchTime(stored: String, now: Long): Long =
        try {
            val seconds = Json.`object`(stored)["fetched"]
            if (seconds is Number) seconds.toLong() * 1000 else now
        } catch (e: IllegalArgumentException) {
            now
        }

    companion object {
        init {
            KeyHandover.register { from, to -> handOver(from, to) }
        }

        private const val MAX_AGE_MILLIS = 86_400_000L

        private const val TEN_MINUTES_MILLIS = 600_000L

        private const val RETRY_MILLIS = 30_000L

        private fun handOver(from: Any?, to: Any?) {
            val source = from as? ZitadelKeySet ?: throw IllegalArgumentException("not a key set")
            val target = to as? ZitadelKeySet ?: throw IllegalArgumentException("not a key set")
            target.held = source.held
            target.fetchedAt = source.fetchedAt
        }

        private fun withoutByteOrderMark(text: String): String =
            if (text.startsWith("\uFEFF")) text.substring(1) else text

        private fun publicKeys(text: String): List<ZitadelPublicKey> {
            val body =
                try {
                    Json.`object`(text)
                } catch (e: IllegalArgumentException) {
                    return emptyList()
                }
            val out = ArrayList<ZitadelPublicKey>()
            for (item in Json.list(body["keys"])) {
                val jwk = Json.map(item)
                var name = Json.text(jwk["alg"])
                if (jwk["alg"] == null) {
                    name =
                        if ("RSA" == jwk["kty"]) {
                            "RS256"
                        } else {
                            when (jwk["crv"]) {
                                "P-256" -> "ES256"
                                "P-384" -> "ES384"
                                "Ed25519" -> "EdDSA"
                                else -> null
                            }
                        }
                }
                val verifies =
                    !jwk.containsKey("key_ops") || Json.list(jwk["key_ops"]).contains("verify")
                if (name != null && "enc" != jwk["use"] && verifies) {
                    val kid = Json.text(jwk["kid"])
                    out.add(ZitadelPublicKey(jwk, name, kid?.let { ZitadelKeyId.of(it) }))
                }
            }
            return out.toList()
        }
    }
}
