package com.zitadel.auth.grant

import com.zitadel.auth.credential.ZitadelRefreshToken
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.port.ZitadelServices
import com.zitadel.auth.telemetry.ZitadelAttributes
import java.time.OffsetDateTime

/**
 * Renews a token set once for all parallel callers, also across servers that share the cache and
 * the locker: a one-use refresh token is never sent twice. The renewed sets are kept sealed in the
 * cache for a minute, one slot for each resource, and a caller that waits for the lock reads them.
 * A refused refresh token throws a renewal-refused failure, and a failure of the server is passed
 * on unchanged.
 */
class ZitadelTokenRenewer(
    private val client: ZitadelTokenClient,
    private val sealer: ZitadelSealer,
    private val services: ZitadelServices,
) {
    /** Renews the set for the default slot, with no resource. */
    fun renew(set: ZitadelTokenSet, resource: ZitadelResourceUrl? = null): ZitadelTokenSet {
        val refresh =
            set.refreshToken ?: throw ZitadelAuthException(ZitadelErrorCode.RENEWAL_REFUSED)
        val key = "zitadel:renewal:" + Bytes.sha256Url(refresh.reveal())
        return services.telemetry.observe(
            ZitadelAttributes.SPAN_SESSION_RENEW,
            LinkedHashMap<String, Any>(),
        ) { attributes ->
            try {
                val next = locked(key, set, refresh, resource)
                attributes[ZitadelAttributes.RENEWAL_RESULT] = "renewed"
                next
            } catch (e: ZitadelAuthException) {
                attributes[ZitadelAttributes.RENEWAL_RESULT] =
                    if (e.code() == ZitadelErrorCode.RENEWAL_REFUSED) "refused"
                    else "temporary_failure"
                throw e
            }
        }
    }

    private fun locked(
        key: String,
        old: ZitadelTokenSet,
        refresh: ZitadelRefreshToken,
        resource: ZitadelResourceUrl?,
    ): ZitadelTokenSet {
        val seconds = maxOf(1L, (services.timeout.toMillis() + 999) / 1000)
        val slot = resource?.value ?: ""
        return services.locker.withLock(key, seconds * 2, seconds * 2) {
            renewLocked(key, old, refresh, resource, slot)
        }
    }

    private fun renewLocked(
        key: String,
        old: ZitadelTokenSet,
        refresh: ZitadelRefreshToken,
        resource: ZitadelResourceUrl?,
        slot: String,
    ): ZitadelTokenSet {
        val stored = cached(key)
        val known = stored[slot]
        if (known != null) {
            return known
        }
        var current: ZitadelRefreshToken? = refresh
        for (one in stored.values) {
            current = one.refreshToken
        }
        val next =
            try {
                client.request(
                    ZitadelRefreshGrant(
                        current,
                        emptyList(),
                        if (resource == null) emptyList() else listOf(resource),
                    ),
                )
            } catch (e: ZitadelAuthException) {
                val refused =
                    e.code() == ZitadelErrorCode.SERVER_REFUSED &&
                        ("invalid_grant" == e.serverError() || "invalid_request" == e.serverError())
                if (!refused) {
                    throw e
                }
                return cached(key)[slot]
                    ?: throw ZitadelAuthException(ZitadelErrorCode.RENEWAL_REFUSED, e)
            }
        val used = current ?: throw ZitadelAuthException.loginRequired(null, null)
        val refreshed = next.refreshToken ?: used
        val full =
            ZitadelTokenSet(
                next.accessToken,
                next.expiresAt,
                refreshed,
                next.idToken ?: old.idToken,
                if (next.scopes.isEmpty()) old.scopes else next.scopes,
            )
        val sets = LinkedHashMap<String, ZitadelTokenSet>(stored)
        sets[slot] = full
        remember(key, sets, refreshed)
        if (used != refresh) {
            remember("zitadel:renewal:" + Bytes.sha256Url(used.reveal()), sets, refreshed)
        }
        return full
    }

    private fun remember(
        key: String,
        sets: Map<String, ZitadelTokenSet>,
        latest: ZitadelRefreshToken,
    ) {
        val wire = LinkedHashMap<String, Any>()
        sets.forEach { (slot, set) ->
            val one = LinkedHashMap<String, Any?>()
            one["AccessToken"] = set.accessToken.reveal()
            one["ExpiresAt"] = set.expiresAt?.toString() ?: NO_TIME
            one["IDToken"] = set.idToken?.reveal() ?: ""
            one["Scopes"] = if (set.scopes.isEmpty()) null else set.scopes.map { it.value }
            wire[slot] = one
        }
        val sealed =
            sealer.seal(
                "renewal",
                Json.write(Json.of("RefreshToken", latest.reveal(), "Sets", wire)),
            )
        try {
            services.cache.put(key, sealed, 60)
        } catch (failure: RuntimeException) {
            return
        }
    }

    private fun cached(key: String): Map<String, ZitadelTokenSet> {
        val out = LinkedHashMap<String, ZitadelTokenSet>()
        val sealed =
            try {
                services.cache.get(key)
            } catch (failure: RuntimeException) {
                return out
            }
        val plain = sealer.open("renewal", sealed) ?: return out
        val renewal = Json.`object`(plain)
        Json.map(renewal["Sets"]).forEach { (slot, value) ->
            val set = Json.map(value)
            val expires = Json.text(set["ExpiresAt"])
            out[slot] =
                ZitadelTokenSet.fromWire(
                    Json.of(
                        "access_token",
                        set["AccessToken"],
                        "expires_at",
                        if (expires == null || expires.startsWith("0001-")) {
                            null
                        } else {
                            OffsetDateTime.parse(expires).toInstant().epochSecond
                        },
                        "refresh_token",
                        renewal["RefreshToken"],
                        "id_token",
                        set["IDToken"],
                        "scopes",
                        set["Scopes"],
                    ),
                )
        }
        return out
    }

    companion object {
        private const val NO_TIME = "0001-01-01T00:00:00Z"
    }
}
