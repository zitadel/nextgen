package com.zitadel.auth.proof

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.jose.ZitadelClaims
import com.zitadel.auth.jose.ZitadelPublicKey
import com.zitadel.auth.jose.ZitadelStandardAlgorithms
import com.zitadel.auth.jose.ZitadelThumbprint
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelMemoryCache
import java.security.MessageDigest
import java.util.Base64
import java.util.Locale
import kotlin.math.abs

/**
 * Checks HTTP message signatures, RFC 9421, with a replay guard that is on by default. The signed
 * data must cover the method, the authority, the path and the query, plus the authorization header
 * and the content digest when the request has them, and the creation time must be within
 * [maxAgeSeconds] of the clock. A signature is accepted only when a key of the checker verifies it,
 * and a token that is bound to a key must be bound to the key that verified it. A used signature is
 * refused as `proof_repeated`, and the replay value is the signed data, so that a second form of
 * the same signature is also refused. A null [replay] turns the replay protection off.
 */
class ZitadelHttpSignatureChecker(
    keys: List<ZitadelPublicKey>,
    private val clock: ZitadelClock,
    private val maxAgeSeconds: Long,
    private val replay: ZitadelReplayGuard?,
) : ZitadelProofChecker {
    private val keys: List<ZitadelPublicKey>

    init {
        if (keys.isEmpty()) {
            throw ZitadelAuthException.config("keys")
        }
        this.keys = keys.toList()
    }

    /**
     * A checker that reads the system clock, with a 60 second age and a replay guard of 100 000
     * entries.
     */
    constructor(keys: List<ZitadelPublicKey>) : this(keys, ZitadelClock.SYSTEM)

    /** A checker with a 60 second age and a replay guard of 100 000 entries that reads [clock]. */
    constructor(
        keys: List<ZitadelPublicKey>,
        clock: ZitadelClock,
    ) : this(keys, clock, 60L, ZitadelReplayGuard(ZitadelMemoryCache(100_000, clock)))

    /**
     * True, because a passing signature check proves the key of the signature. The key is one of
     * the keys of the checker, and it must match the thumbprint that a bound token names.
     */
    override fun bindsKey(): Boolean = true

    /**
     * Checks the signature of the request. The request must carry a `Signature-Input` and a
     * `Signature` header, a body that is not multipart and at most 1 MiB, and a content digest when
     * it has a body or a method that carries one. A signature that no key verifies, or that does
     * not match the claims, throws `proof_invalid`. A repeated signature throws `proof_repeated`.
     */
    override fun check(request: ZitadelHttpRequest, claims: ZitadelClaims): Map<String, String> {
        val input = parse(request.header("signature-input")) ?: throw Signatures.invalid()
        val media =
            (request.header("content-type") ?: "")
                .trim { Character.isWhitespace(it) }
                .lowercase(Locale.ROOT)
        val data = request.body
        if (media.startsWith("multipart/") || data.size > Signatures.MAX_BODY) {
            throw Signatures.invalid()
        }
        val required = mutableListOf("@method", "@authority", "@path", "@query")
        if (request.header("authorization") != null) {
            required.add("authorization")
        }
        if (
            data.isNotEmpty() ||
                Signatures.WITH_BODY.contains(request.method) ||
                input.names.contains("content-digest") ||
                request.header("content-digest") != null
        ) {
            required.add("content-digest")
            if (Signatures.contentDigest(data) != request.header("content-digest")) {
                throw Signatures.invalid()
            }
        }
        if (!input.names.containsAll(required)) {
            throw Signatures.invalid()
        }
        val now = clock.now().toEpochMilli() / 1000.0
        val created = input.params["created"]
        val fresh =
            created != null &&
                NUMBER.matches(created) &&
                abs(now - created.toLong()) <= maxAgeSeconds.toDouble()
        if (!fresh) {
            throw Signatures.invalid()
        }
        val expires = input.params["expires"]
        if (expires != null && !(NUMBER.matches(expires) && now <= expires.toLong())) {
            throw Signatures.invalid()
        }
        val found = request.header("signature")?.let { SIGNATURE.matchEntire(it) }
        val signed = Signatures.base(request, input.names, input.raw)
        if (found == null || signed == null) {
            throw Signatures.invalid()
        }
        val signature =
            try {
                Base64.getDecoder().decode(found.groupValues[1])
            } catch (e: IllegalArgumentException) {
                throw Signatures.invalid()
            }
        val keyId = input.params["keyid"]
        for (key in keys) {
            if (!keyId.isNullOrEmpty() && key.keyId?.value != keyId) {
                continue
            }
            val algorithm =
                ZitadelStandardAlgorithms.all().firstOrNull { it.name == key.algorithm } ?: continue
            if (!algorithm.verify(key, signed, signature)) {
                continue
            }
            if (
                claims.values.containsKey("cnf") &&
                    !bindsThumbprint(ZitadelThumbprint.of(key), claims)
            ) {
                continue
            }
            val value = String(signed, Charsets.UTF_8)
            if (replay != null && !replay.first("signature", value, 2 * maxAgeSeconds + 1)) {
                throw ZitadelAuthException.standard(
                    ZitadelErrorCode.PROOF_REPEATED,
                    "RFC 9421",
                    null,
                )
            }
            return emptyMap()
        }
        throw Signatures.invalid()
    }

    /**
     * True when the `cnf` binding of the claims names the thumbprint of the key that verified the
     * signature.
     */
    private fun bindsThumbprint(thumbprint: String, claims: ZitadelClaims): Boolean {
        val bound = Json.text(Json.map(claims.get("cnf"))["jkt"]) ?: return false
        return MessageDigest.isEqual(Bytes.utf8(thumbprint), Bytes.utf8(bound))
    }

    /**
     * The covered components and the parameters of a `Signature-Input` header. A component name
     * that repeats, a name that is not quoted, more than 32 names, or a parameter without `=` gives
     * null.
     */
    private fun parse(header: String?): Input? {
        if (header == null || !header.startsWith("sig1=(")) {
            return null
        }
        val raw = header.substring(5)
        val end = raw.indexOf(')')
        if (end < 0) {
            return null
        }
        val names = ArrayList<String>()
        val distinct = HashSet<String>()
        for (item in raw.substring(1, end).split(" ")) {
            if (item.isEmpty()) {
                continue
            }
            val name = if (item.startsWith("\"")) unquote(item) else null
            if (name == null || !distinct.add(name.lowercase(Locale.ROOT)) || names.size >= 32) {
                return null
            }
            names.add(name)
        }
        val params = HashMap<String, String>()
        for (item in raw.substring(end + 1).removePrefix(";").split(";")) {
            val at = item.indexOf('=')
            if (at < 0) {
                return null
            }
            val value = item.substring(at + 1)
            params[item.substring(0, at)] = unquote(value) ?: value
        }
        return Input(raw, names, params)
    }

    /**
     * The text of a quoted JSON string, or the value unchanged when it is not quoted. A bad quote
     * gives null.
     */
    private fun unquote(value: String): String? {
        if (!value.startsWith("\"")) {
            return value
        }
        return try {
            Json.parse(value) as? String
        } catch (e: IllegalArgumentException) {
            null
        }
    }

    private class Input(val raw: String, val names: List<String>, val params: Map<String, String>)

    private companion object {
        val SIGNATURE = Regex("^sig1=:([A-Za-z0-9+/=]++):?\$")
        val NUMBER = Regex("\\d{1,15}")
    }
}
