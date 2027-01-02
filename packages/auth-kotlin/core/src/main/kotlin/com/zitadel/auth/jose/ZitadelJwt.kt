package com.zitadel.auth.jose

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.port.ZitadelClock
import java.util.Collections
import java.util.Locale
import kotlin.math.abs

/**
 * Creates and checks a signed JWT, RFC 7519. A token is checked for its signature first, then its
 * times, its type, its issuer and its audience. A token whose algorithm is not in the list, or that
 * has a critical header, is refused before any key is read. The leeway is in seconds and applies to
 * the expiry and to the times that are not yet valid.
 */
class ZitadelJwt(
    algorithms: List<ZitadelAlgorithm>?,
    private val clock: ZitadelClock,
    private val leewaySeconds: Long,
) {
    private val algorithms: List<ZitadelAlgorithm> =
        (algorithms ?: ZitadelStandardAlgorithms.all()).toList()

    init {
        if (this.algorithms.any { it.name == "none" || it.name.startsWith("HS") }) {
            throw ZitadelAuthException.config("algorithms")
        }
    }

    /**
     * A verifier with the five standard algorithms, the system clock and a leeway of 60 seconds.
     */
    constructor() : this(null, ZitadelClock.SYSTEM, 60L)

    /** A verifier with the five standard algorithms, the given clock and a leeway of 60 seconds. */
    constructor(clock: ZitadelClock) : this(null, clock, 60L)

    /**
     * The shared constants and the parsing helpers of the verifier. The maximum time is the largest
     * value that is read as a time, as in each Zitadel library.
     */
    companion object {
        private const val MAX_SECONDS = 1e15

        private val SHAPE = Regex("[A-Za-z0-9_-]++\\.[A-Za-z0-9_-]++\\.[A-Za-z0-9_-]++")

        /** True if the text has the form of a signed JWT, so an opaque token is not one. */
        fun looksLike(token: String): Boolean = SHAPE.matches(token)

        /**
         * The claims of the token without any check. Use it only to choose what to check next. A
         * middle part that is not a JSON object throws `token_invalid`.
         */
        fun peek(token: String): ZitadelClaims {
            try {
                val parts = token.split(".")
                return ZitadelClaims(record(if (parts.size > 1) parts[1] else ""))
            } catch (e: IllegalArgumentException) {
                throw invalid("malformed")
            }
        }

        private fun isTime(value: Any?): Boolean =
            value is Number && abs(value.toDouble()) < MAX_SECONDS

        private fun number(value: Any?): Double =
            (value as? Number)?.toDouble() ?: throw invalid("exp")

        private fun mediaType(value: String): String =
            value.lowercase(Locale.ROOT).replaceFirst(Regex("^application/"), "")

        private fun record(part: String): Map<String, Any?> =
            Json.`object`(Bytes.strictUtf8(Bytes.fromBase64Url(part)))

        private fun invalid(reason: String): ZitadelAuthException =
            ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID, IllegalArgumentException(reason))
    }

    /**
     * Creates a signed JWT with the claims and the signer. The header holds `typ`, `alg` and `kid`,
     * and the key's algorithm and key ID are used, so the signature matches the key that the
     * verifier will read.
     */
    fun sign(claims: Map<String, Any?>, signer: ZitadelSigner): String =
        sign(claims, signer, emptyMap())

    /**
     * Creates a signed JWT with the claims, the signer and extra header members. The header members
     * of the caller are added after `typ`, and `alg` and `kid` always come from the signer.
     */
    fun sign(claims: Map<String, Any?>, signer: ZitadelSigner, header: Map<String, Any?>): String {
        val key = signer.publicKey
        val head = LinkedHashMap<String, Any?>()
        head["typ"] = "JWT"
        head.putAll(header)
        head["alg"] = key.algorithm
        key.keyId?.let { head["kid"] = it.value }
        val input = Bytes.base64Url(Json.write(head)) + "." + Bytes.base64Url(Json.write(claims))
        return input + "." + Bytes.base64Url(signer.sign(Bytes.utf8(input)))
    }

    /**
     * Checks the signature, the times, and what the expectation names. The keys function gives the
     * candidate keys for the `kid` of the token, which may be null when the token has none. A token
     * that fails any check throws `token_invalid`, or `token_expired` when only the expiry is past.
     *
     * @throws ZitadelAuthException `token_invalid` or `token_expired`.
     */
    fun verify(
        token: String,
        keys: (String?) -> List<ZitadelPublicKey>,
        want: ZitadelJwtExpectation,
    ): ZitadelClaims {
        val parts = token.split(".")
        if (parts.size != 3) {
            throw invalid("malformed")
        }
        val header: Map<String, Any?>
        val claims: Map<String, Any?>
        val signature: ByteArray
        try {
            header = record(parts[0])
            claims = record(parts[1])
            signature = Bytes.fromBase64Url(parts[2])
        } catch (e: IllegalArgumentException) {
            throw invalid("malformed")
        }
        val found = algorithms.firstOrNull { it.name == header["alg"] }
        if (found == null || header.containsKey("crit")) {
            throw invalid("algorithm")
        }
        val kid = header["kid"] as? String
        val signed = Bytes.utf8(parts[0] + "." + parts[1])
        var verified = false
        for (key in keys(kid)) {
            val keyId = key.keyId
            if (
                (kid == null || keyId == null || keyId.value == kid) &&
                    found.verify(key, signed, signature)
            ) {
                verified = true
                break
            }
        }
        if (!verified) {
            throw invalid("signature")
        }
        check(header, claims, want)
        return ZitadelClaims(claims)
    }

    private fun check(
        header: Map<String, Any?>,
        claims: Map<String, Any?>,
        want: ZitadelJwtExpectation,
    ) {
        val now = clock.now().toEpochMilli() / 1000.0
        val exp = claims["exp"]
        val expInvalid = if (claims.containsKey("exp")) !isTime(exp) else want.requireExpiry
        if (expInvalid) {
            throw invalid("exp")
        }
        if (exp != null && now >= number(exp) + leewaySeconds) {
            throw ZitadelAuthException(ZitadelErrorCode.TOKEN_EXPIRED)
        }
        for (name in listOf("nbf", "iat")) {
            if (
                claims.containsKey(name) &&
                    (!isTime(claims[name]) || now < number(claims[name]) - leewaySeconds)
            ) {
                throw invalid(name)
            }
        }
        val types = want.types
        if (types != null) {
            val type = (header["typ"] as? String)?.let { mediaType(it) } ?: ""
            if (types.map { mediaType(it) }.none { type == it }) {
                throw invalid("typ")
            }
        }
        val issuer = want.issuer
        if (issuer != null && issuer != claims["iss"]) {
            throw invalid("iss")
        }
        val audiences = want.audiences
        if (audiences != null) {
            val aud = claims["aud"]
            val list: List<Any?> = if (aud is List<*>) aud else Collections.singletonList(aud)
            if (audiences.none { list.contains(it) }) {
                throw invalid("aud")
            }
        }
    }
}
