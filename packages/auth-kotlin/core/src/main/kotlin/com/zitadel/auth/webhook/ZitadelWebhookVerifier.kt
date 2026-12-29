package com.zitadel.auth.webhook

import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.jose.ZitadelDecrypter
import com.zitadel.auth.jose.ZitadelJwt
import com.zitadel.auth.jose.ZitadelJwtExpectation
import com.zitadel.auth.jose.ZitadelPublicKey
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelMemoryCache
import com.zitadel.auth.proof.ZitadelReplayGuard
import java.security.MessageDigest
import kotlin.math.abs

private val TIME = Regex("[0-9]{1,15}")

private val MAC = Regex("[0-9a-fA-F]{64}")

private val ENCRYPTED = Regex("[\\w-]+(\\.[\\w-]*){4}")

/**
 * Makes sure that a call of ZITADEL Actions is genuine and recent. The signature header carries a
 * time and one or more HMAC-SHA256 signatures over the time and the raw body. A call whose time is
 * outside the tolerance, whose body is larger than the limit, or whose signature does not match is
 * refused with `webhook_invalid`. A body that is an encrypted JWE is opened with the decrypter and
 * its inner signed JWT is checked with the keys, and any other body must be JSON.
 */
class ZitadelWebhookVerifier(
    signingKey: ZitadelSecret?,
    clock: ZitadelClock?,
    private val options: Options = ZitadelWebhookVerifier.Options.defaults(),
) {
    private val key: ZitadelSecret
    private val clock: ZitadelClock
    private val replay: ZitadelReplayGuard?

    init {
        if (signingKey == null) {
            throw ZitadelAuthException.config("signingKey")
        }
        val tolerance = options.toleranceSeconds
        if (tolerance != null && tolerance <= 0) {
            throw ZitadelAuthException.config("tolerance")
        }
        val limit = options.bodyLimit
        if (limit != null && limit <= 0) {
            throw ZitadelAuthException.config("bodyLimit")
        }
        if ((options.decrypter == null) != (options.keys == null)) {
            throw ZitadelAuthException.config("decrypter")
        }
        key = signingKey
        this.clock = clock ?: ZitadelClock.SYSTEM
        replay =
            if (options.replayProtection == false) {
                null
            } else {
                options.replay ?: ZitadelReplayGuard(ZitadelMemoryCache(100_000, this.clock))
            }
    }

    /**
     * The options of a [ZitadelWebhookVerifier]. Every member may be null. A null
     * [toleranceSeconds] means 300 seconds, and a null [bodyLimit] means 1 MiB. Without a [replay]
     * guard, a guard in the memory of the process is used, and [replayProtection] set to false
     * turns the replay check off. A [decrypter] and [keys] are set together, or neither is set. A
     * tolerance or body limit that is not positive, or a decrypter without keys, is refused with a
     * configuration error.
     */
    data class Options(
        val toleranceSeconds: Long? = null,
        val bodyLimit: Int? = null,
        val decrypter: ZitadelDecrypter? = null,
        val replay: ZitadelReplayGuard? = null,
        val keys: ((String?) -> List<ZitadelPublicKey>)? = null,
        val replayProtection: Boolean? = null,
    ) {
        companion object {
            /** The options with every member null, so that every default applies. */
            fun defaults(): Options = Options()
        }
    }

    /**
     * The body of a checked call, as bytes. The call is refused with `webhook_invalid` when its
     * time is missing or outside the tolerance, when its body is larger than the limit, when no
     * signature matches, or when a replay guard has seen the same signed call before. The replay
     * guard keeps the signed call for twice the tolerance plus one second. An encrypted body
     * returns the JSON of its verified claims. A configured key that cannot be read now throws its
     * temporary error unchanged.
     */
    fun verify(request: ZitadelHttpRequest): ByteArray {
        val tolerance: Long = options.toleranceSeconds ?: 300L
        val parts = (request.header("zitadel-signature") ?: "").split(",")
        var time = ""
        for (part in parts) {
            val field = fieldOf(part)
            if (field[0] == "t" && field.size > 1) {
                time = field[1]
                break
            }
        }
        if (!TIME.matches(time)) {
            throw invalid()
        }
        val seconds = time.toLong()
        val skew = abs(clock.now().toEpochMilli() - seconds * 1000)
        if (skew > tolerance.coerceAtMost(Long.MAX_VALUE / 1000) * 1000) {
            throw invalid()
        }
        val body = request.body
        if (body.size > (options.bodyLimit ?: (1 shl 20))) {
            throw invalid()
        }
        val signed = Bytes.concat(Bytes.utf8("$time."), body)
        val expected = Bytes.hmacSha256(Bytes.utf8(key.reveal()), signed)
        var match = false
        for (part in parts) {
            val field = fieldOf(part)
            if (field[0] == "v1" && field.size > 1 && MAC.matches(field[1])) {
                match =
                    match or
                        MessageDigest.isEqual(expected, java.util.HexFormat.of().parseHex(field[1]))
            }
        }
        if (!match) {
            throw invalid()
        }
        val guard = replay
        if (
            guard != null &&
                !guard.first("webhook", Bytes.base64Url(Bytes.sha256(signed)), tolerance * 2 + 1)
        ) {
            throw invalid()
        }
        return decrypt(body)
    }

    private fun decrypt(body: ByteArray): ByteArray {
        val text = String(body, Charsets.UTF_8)
        if (!ENCRYPTED.matches(text)) {
            if (options.decrypter != null) {
                throw invalid()
            }
            try {
                Json.parse(text)
            } catch (e: IllegalArgumentException) {
                throw invalid()
            }
            return body
        }
        val decrypter = options.decrypter ?: throw invalid()
        val keys = options.keys ?: throw invalid()
        try {
            val inner = decrypter.decrypt(text)
            val claims =
                ZitadelJwt(clock).verify(inner, keys, ZitadelJwtExpectation.any().expiryOptional())
            return Bytes.utf8(Json.write(claims.values))
        } catch (e: ZitadelAuthException) {
            if (e.temporary()) {
                throw e
            }
            throw ZitadelAuthException(ZitadelErrorCode.WEBHOOK_INVALID, e)
        } catch (e: RuntimeException) {
            throw ZitadelAuthException(ZitadelErrorCode.WEBHOOK_INVALID, e)
        }
    }

    private fun fieldOf(part: String): List<String> =
        part.trim { Character.isWhitespace(it) }.split("=", limit = 3)

    private fun invalid(): ZitadelAuthException =
        ZitadelAuthException(ZitadelErrorCode.WEBHOOK_INVALID)
}
