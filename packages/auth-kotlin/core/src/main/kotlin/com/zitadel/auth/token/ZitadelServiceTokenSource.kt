package com.zitadel.auth.token

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.grant.ZitadelGrant
import com.zitadel.auth.grant.ZitadelTokenClient
import com.zitadel.auth.grant.ZitadelTokenSet
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.port.ZitadelServices
import com.zitadel.auth.proof.ZitadelProofSender
import java.time.Instant
import java.util.concurrent.Callable
import java.util.concurrent.ExecutionException
import java.util.concurrent.FutureTask

/**
 * A token for the application itself. It is held in memory and, when a sealer is given, in the
 * shared cache, and it is fetched again thirty seconds before it expires. Concurrent callers wait
 * for one fetch, which runs on its own thread so that a caller that gives up does not cancel it for
 * the others. The sealer may be null, in which case the token is not cached across servers. A token
 * that was revoked is never given again.
 */
class ZitadelServiceTokenSource(
    private val client: ZitadelTokenClient,
    private val services: ZitadelServices,
    private val sealer: ZitadelSealer?,
    private val grant: ZitadelGrant,
    private val id: () -> String,
    private val sender: ZitadelProofSender?,
) : ZitadelTokenSource {
    private var held: ZitadelAccessToken? = null
    private var until: Long = 0
    private var flight: FutureTask<ZitadelAccessToken>? = null
    internal var revocations: ZitadelRevocations = ZitadelRevocations()

    /** The proof that goes with the token, or null when none was given. */
    override fun proof(): ZitadelProofSender? = sender

    /**
     * The token in memory when it is still valid, or else the token of the shared fetch. An
     * interrupted caller gets a try-again failure with the thread interrupt set again, and the
     * fetch goes on for the others.
     */
    override fun token(): ZitadelAccessToken {
        val fetch: FutureTask<ZitadelAccessToken> =
            synchronized(this) {
                val now = services.clock.now().toEpochMilli()
                val current = held
                if (current != null && until > now && !revocations.has(current.reveal())) {
                    return current
                }
                val running = flight
                if (running != null && !running.isDone) {
                    running
                } else {
                    val next = FutureTask<ZitadelAccessToken>(Callable { fetch() })
                    flight = next
                    Thread.ofVirtual().start(next)
                    next
                }
            }
        return try {
            fetch.get()
        } catch (e: InterruptedException) {
            Thread.currentThread().interrupt()
            throw ZitadelAuthException(ZitadelErrorCode.TRY_AGAIN, e)
        } catch (e: ExecutionException) {
            val cause = e.cause
            if (cause is ZitadelAuthException) {
                throw cause
            }
            if (cause is RuntimeException) {
                throw cause
            }
            throw ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, cause)
        }
    }

    private fun fetch(): ZitadelAccessToken {
        val now = services.clock.now().toEpochMilli()
        val sealing = sealer
        val key = if (sealing == null) null else "zitadel:token:" + Bytes.sha256Url(id())
        if (key != null) {
            revocations.keys.add(key)
        }
        val sealed = if (key == null) null else services.cache.get(key)
        val plain = if (sealed == null) null else sealing?.open("service-token", sealed)
        if (plain != null) {
            val cached = Json.`object`(plain)
            val expires = Json.text(cached["Expires"])
            val token = Json.text(cached["Token"])
            if (expires != null && token != null) {
                val end = Instant.parse(expires).toEpochMilli() - 30_000
                if (end > now && !revocations.has(token)) {
                    return store(ZitadelAccessToken.of(token), end)
                }
            }
        }
        val set: ZitadelTokenSet = client.request(grant)
        val expiresAt = set.expiresAt
        val end = (expiresAt?.toEpochMilli() ?: (now + 60_000)) - 30_000
        val token = store(set.accessToken, end)
        val life = Math.floorDiv(end - now, 1000L)
        if (key != null && sealing != null && expiresAt != null && life > 0) {
            services.cache.put(
                key,
                sealing.seal(
                    "service-token",
                    Json.write(Json.of("Token", token.reveal(), "Expires", expiresAt.toString())),
                ),
                life,
            )
            if (revocations.has(token.reveal())) {
                ZitadelRevocations.forget(services, sealing, key, token.reveal())
            }
        }
        return token
    }

    @Synchronized
    private fun store(token: ZitadelAccessToken, end: Long): ZitadelAccessToken {
        held = token
        until = end
        return token
    }
}
