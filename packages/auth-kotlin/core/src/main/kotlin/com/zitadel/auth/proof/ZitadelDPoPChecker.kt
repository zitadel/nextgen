package com.zitadel.auth.proof

import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.jose.ZitadelClaims
import com.zitadel.auth.jose.ZitadelPublicKey
import com.zitadel.auth.jose.ZitadelStandardAlgorithms
import com.zitadel.auth.jose.ZitadelThumbprint
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelQuota
import java.security.MessageDigest
import kotlin.math.abs
import kotlin.math.ceil

/**
 * Checks DPoP proofs, RFC 9449, in the order that all Zitadel auth libraries share. A proof must be
 * a single `dpop+jwt` with an allowed algorithm and a public key, its signature must verify, and it
 * must name the method and the address of the request, a fresh time, a hash of the token and a
 * `jti` that was not seen before. A token bound to a key must be bound to the key of the proof. A
 * proof that is refused throws a [ZitadelProofRefusedException] that names the RFC 9449 error, and
 * that carries a fresh `DPoP-Nonce` when a nonce sealer is given. The window is at most 300
 * seconds.
 */
class ZitadelDPoPChecker(
    replay: ZitadelReplayGuard?,
    algorithms: List<String>?,
    windowSeconds: Long?,
    nonce: ZitadelSealer?,
    private val bearerAllowed: Boolean,
    clock: ZitadelClock?,
    maxProofsPerUser: Int?,
) : ZitadelProofChecker {
    private val replay: ZitadelReplayGuard =
        replay ?: throw ZitadelAuthException.config("replayGuard")
    private val window: Long = windowSeconds ?: MAX_WINDOW
    private val algorithmNames: List<String>
    private val proofsPerUser: Int = maxProofsPerUser ?: DEFAULT_PROOFS_PER_USER
    private val nonceSealer: ZitadelSealer? = nonce
    private val clock: ZitadelClock = clock ?: ZitadelClock.SYSTEM

    init {
        if (window <= 0 || window > MAX_WINDOW) {
            throw ZitadelAuthException.config("window")
        }
        val names = (algorithms ?: DEFAULTS).toList()
        if (
            names.isEmpty() ||
                !names.all { name -> ZitadelStandardAlgorithms.all().any { it.name == name } }
        ) {
            throw ZitadelAuthException.config("algorithms")
        }
        algorithmNames = names
        if (proofsPerUser < 1) {
            throw ZitadelAuthException.config("maxProofsPerUser")
        }
    }

    /** A checker with the default algorithms, window, clock and limit, and no nonce. */
    constructor(replay: ZitadelReplayGuard?) : this(replay, null, null, null, false, null, null)

    /**
     * A checker with the default limit of 5000 proofs per user. Any of [algorithms],
     * [windowSeconds], [nonce] and [clock] may be null, and the defaults apply.
     */
    constructor(
        replay: ZitadelReplayGuard?,
        algorithms: List<String>?,
        windowSeconds: Long?,
        nonce: ZitadelSealer?,
        allowBearer: Boolean,
        clock: ZitadelClock?,
    ) : this(replay, algorithms, windowSeconds, nonce, allowBearer, clock, null)

    /**
     * True, because a passing DPoP check proves the key that the token is bound to. The check
     * refuses a token that is not bound to the key of the proof.
     */
    override fun bindsKey(): Boolean = true

    /** True when the checker accepts a bearer token next to the proof. It is false by default. */
    fun allowBearer(): Boolean = bearerAllowed

    /** The JOSE names of the algorithms that the checker accepts, in the order they were given. */
    fun algorithms(): List<String> = algorithmNames

    /** The most unexpired proofs that one user and client can hold. */
    fun maxProofsPerUser(): Int = proofsPerUser

    /**
     * Checks the request. The proof is read only when the request has exactly one `DPoP` header and
     * exactly one `Authorization` header of the DPoP scheme. Any proof that does not pass throws,
     * and a proof that passes is recorded so that it cannot be used again. A replay store that is
     * down throws `store_unavailable`.
     */
    override fun check(request: ZitadelHttpRequest, claims: ZitadelClaims): Map<String, String> {
        val proofs = request.headerValues("dpop")
        val authorizations = request.headerValues("authorization")
        val proof = if (proofs.size == 1) proofs[0] else null
        val authorization = if (authorizations.size == 1) authorizations[0] else null
        if (
            proof == null ||
                proof.length > MAX_PROOF_LENGTH ||
                proof.contains(",") ||
                authorization == null ||
                authorization.contains(",")
        ) {
            throw refused("invalid_dpop_proof")
        }
        val space = authorization.indexOf(' ')
        val token =
            if (space < 0) ""
            else authorization.substring(space + 1).trim { Character.isWhitespace(it) }
        if (
            space < 0 ||
                !authorization.substring(0, space).equals("dpop", ignoreCase = true) ||
                token.isEmpty()
        ) {
            throw refused("invalid_token")
        }
        val opened =
            try {
                open(proof)
            } catch (e: IllegalArgumentException) {
                throw refused("invalid_dpop_proof")
            }
        val body = opened.claims
        val target = (body["htu"] as? String)?.let { Urls.any(it) }
        val url = request.url
        if (
            url.scheme == null ||
                url.rawAuthority == null ||
                request.method != body["htm"] ||
                target == null ||
                target.scheme == null ||
                target.rawAuthority == null ||
                target.rawAuthority.contains("@") ||
                Urls.host(target) == null ||
                Urls.host(url) == null ||
                Targets.canonical(target) != Targets.canonical(url)
        ) {
            throw refused("invalid_dpop_proof")
        }
        val now = clock.now().toEpochMilli() / 1000.0
        val iat = body["iat"] as? Number
        val ath = body["ath"] as? String
        if (
            iat == null ||
                !(abs(now - iat.toDouble()) <= window.toDouble()) ||
                Json.text(body["jti"]) == null ||
                ath == null ||
                !MessageDigest.isEqual(Bytes.utf8(Bytes.sha256Url(token)), Bytes.utf8(ath))
        ) {
            throw refused("invalid_dpop_proof")
        }
        val thumbprint = ZitadelThumbprint.of(opened.key)
        val bound = Json.text(Json.map(claims.get("cnf"))["jkt"])
        if (bound == null || !MessageDigest.isEqual(Bytes.utf8(thumbprint), Bytes.utf8(bound))) {
            throw refused("invalid_token")
        }
        val headers = checkNonce(body["nonce"], now)
        val life = ceil(iat.toDouble() - now + window + 1).toLong()
        val quota = ZitadelQuota(proofOwner(claims, thumbprint), proofsPerUser)
        if (!replay.first("dpop", thumbprint + "." + body["jti"], life, quota)) {
            throw ZitadelProofRefusedException(
                "invalid_dpop_proof",
                ZitadelErrorCode.PROOF_REPEATED,
                emptyMap(),
            )
        }
        return headers
    }

    /**
     * The owner of a proof: one user and client. A token without `sub` counts against its key, so
     * that such tokens do not share one limit. The owner is written as the JSON text of the parts,
     * as the other Zitadel auth libraries write it, and it is hashed before it is stored.
     */
    private fun proofOwner(claims: ZitadelClaims, thumbprint: String): String {
        val sub = claims.get("sub") as? String
        val subject = sub != null && sub.isNotEmpty()
        val issuer = (claims.get("iss") as? String)?.let { quoted(it) } ?: "null"
        val kind = if (subject) "[\"sub\"," else "[\"jkt\","
        val user = quoted(if (sub != null && sub.isNotEmpty()) sub else thumbprint)
        val client = (claims.get("client_id") as? String)?.let { quoted(it) } ?: "null"
        return kind + issuer + "," + user + "," + client + "]"
    }

    /**
     * The JSON text of a string, as `JSON.stringify` writes it. A quote, a backslash and the
     * control characters are escaped, and a lone surrogate is written as a `\u` escape, so that
     * every library writes the same owner.
     */
    private fun quoted(value: String): String {
        val out = StringBuilder("\"")
        var at = 0
        while (at < value.length) {
            val c = value[at]
            when (c) {
                '"' -> out.append("\\\"")
                '\\' -> out.append("\\\\")
                '\b' -> out.append("\\b")
                '\u000C' -> out.append("\\f")
                '\n' -> out.append("\\n")
                '\r' -> out.append("\\r")
                '\t' -> out.append("\\t")
                else -> {
                    val paired =
                        Character.isHighSurrogate(c) &&
                            at + 1 < value.length &&
                            Character.isLowSurrogate(value[at + 1])
                    if (paired) {
                        out.append(c).append(value[at + 1])
                        at++
                    } else if (c < ' ' || Character.isSurrogate(c)) {
                        out.append(String.format(java.util.Locale.ROOT, "\\u%04x", c.code))
                    } else {
                        out.append(c)
                    }
                }
            }
            at++
        }
        return out.append('"').toString()
    }

    /**
     * Checks the nonce of a proof. Without a nonce sealer nothing is checked and no header is sent.
     * A nonce that is fresh is accepted; one that is older than half the window gets a new nonce in
     * the answer. A nonce that is forged, malformed or older than the window is refused as
     * `use_dpop_nonce`, with a fresh nonce in the headers.
     */
    private fun checkNonce(nonce: Any?, now: Double): Map<String, String> {
        val sealer = nonceSealer ?: return emptyMap()
        val plain = (nonce as? String)?.let { sealer.open("dpop-nonce", it) }
        val age: Double? =
            if (plain != null && NUMBER.matches(plain)) now - plain.toLong() else null
        if (age != null && abs(age) <= window.toDouble() && age <= window / 2.0) {
            return emptyMap()
        }
        val headers = mapOf("dpop-nonce" to sealer.seal("dpop-nonce", now.toLong().toString()))
        if (age == null || abs(age) > window.toDouble()) {
            throw ZitadelProofRefusedException(
                "use_dpop_nonce",
                ZitadelErrorCode.PROOF_INVALID,
                headers,
            )
        }
        return headers
    }

    /**
     * Reads the proof as a compact JWS with the `dpop+jwt` type. The header carries a public JWK
     * and an allowed algorithm, and the signature must verify with that key. Any other shape throws
     * an [IllegalArgumentException], which the caller turns into `invalid_dpop_proof`.
     */
    private fun open(proof: String): Opened {
        val parts = proof.split(".")
        if (parts.size != 3) {
            throw IllegalArgumentException("not a JWT")
        }
        val header = Json.`object`(Bytes.strictUtf8(Bytes.fromBase64Url(parts[0])))
        val jwk = publicJwk(header["jwk"])
        val found = ZitadelStandardAlgorithms.all().firstOrNull { it.name == header["alg"] }
        if (
            header["typ"] != "dpop+jwt" ||
                header.containsKey("crit") ||
                jwk == null ||
                found == null ||
                !algorithmNames.contains(found.name)
        ) {
            throw IllegalArgumentException("header")
        }
        val key = ZitadelPublicKey(jwk, found.name, null)
        if (
            !found.verify(key, Bytes.utf8(parts[0] + "." + parts[1]), Bytes.fromBase64Url(parts[2]))
        ) {
            throw IllegalArgumentException("signature")
        }
        return Opened(Json.`object`(Bytes.strictUtf8(Bytes.fromBase64Url(parts[1]))), key)
    }

    /**
     * The public JWK of a proof, with only the members of its key type. A key that carries a
     * private member, or that does not have every member of its type as text, gives null.
     */
    private fun publicJwk(value: Any?): Map<String, Any?>? {
        val members = Json.map(value)
        val names =
            when (members["kty"].toString()) {
                "RSA" -> listOf("kty", "n", "e")
                "EC" -> listOf("kty", "crv", "x", "y")
                "OKP" -> listOf("kty", "crv", "x")
                else -> return null
            }
        if (
            PRIVATE_MEMBERS.any { members.containsKey(it) } || !names.all { members[it] is String }
        ) {
            return null
        }
        val jwk = LinkedHashMap<String, Any?>()
        for (name in names) {
            jwk[name] = members[name]
        }
        return if (ZitadelThumbprint.usable(jwk)) jwk else null
    }

    private fun refused(name: String): ZitadelProofRefusedException =
        ZitadelProofRefusedException(name, ZitadelErrorCode.PROOF_INVALID, emptyMap())

    private class Opened(val claims: Map<String, Any?>, val key: ZitadelPublicKey)

    private companion object {
        const val MAX_WINDOW = 300L
        const val DEFAULT_PROOFS_PER_USER = 5000
        const val MAX_PROOF_LENGTH = 4096
        val DEFAULTS: List<String> = listOf("RS256", "PS256", "ES256", "ES384", "EdDSA")
        val PRIVATE_MEMBERS: List<String> = listOf("d", "p", "q", "dp", "dq", "qi", "oth", "k")
        val NUMBER = Regex("\\d{1,15}")
    }
}
