package com.zitadel.auth.proof

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.jose.ZitadelJwt
import com.zitadel.auth.jose.ZitadelPublicKey
import com.zitadel.auth.jose.ZitadelSigner
import com.zitadel.auth.jose.ZitadelThumbprint
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttpRequest
import java.security.SecureRandom

/**
 * Sends DPoP proofs, RFC 9449, with an ES256 or Ed25519 key. The public key of the signer is
 * checked when the sender is made: it must be an EC P-256 or an Ed25519 key that is usable as a
 * JWK. The `alg`, `ext`, `key_ops`, `use` and `kid` members are left out of the JWK that every
 * proof carries. A signer that is missing or has another key throws a configuration failure.
 */
class ZitadelDPoPSender(signer: ZitadelSigner?, private val clock: ZitadelClock) :
    ZitadelProofSender {
    private val signer: ZitadelSigner = signer ?: throw ZitadelAuthException.config("dpop")
    private val key: ZitadelPublicKey
    private val algorithmName: String

    /** A sender that reads the system clock. */
    constructor(signer: ZitadelSigner?) : this(signer, ZitadelClock.SYSTEM)

    init {
        val found: ZitadelPublicKey? = this.signer.publicKey
        if (found == null) {
            throw ZitadelAuthException.config("dpop")
        }
        val name = found.algorithm ?: throw ZitadelAuthException.config("dpop")
        val jwk = LinkedHashMap<String, Any?>(found.jwk)
        for (member in listOf("alg", "key_ops", "ext", "use", "kid")) {
            jwk.remove(member)
        }
        val kty = if (name == "ES256") "EC" else if (name == "EdDSA") "OKP" else null
        val crv = if (name == "ES256") "P-256" else "Ed25519"
        if (
            kty == null || kty != jwk["kty"] || crv != jwk["crv"] || !ZitadelThumbprint.usable(jwk)
        ) {
            throw ZitadelAuthException.config("dpop")
        }
        key = ZitadelPublicKey(jwk, name, null)
        algorithmName = name
    }

    /**
     * The RFC 7638 thumbprint of the public key that signs the proofs, which a token is bound to.
     */
    fun thumbprint(): String = ZitadelThumbprint.of(key)

    /** The JOSE name of the algorithm of the proofs: `ES256` or `EdDSA`. */
    fun algorithm(): String = algorithmName

    /**
     * A copy of the request with a `DPoP` header. With a token, the copy also has the
     * `Authorization` header of the DPoP scheme. The proof binds the method, the canonical address,
     * the time, a random `jti`, the nonce and the hash of the token. Token, introspection and
     * revocation requests pass no token. A signer that fails throws its own failure.
     */
    override fun prove(
        request: ZitadelHttpRequest,
        token: ZitadelAccessToken?,
        nonce: String?,
    ): ZitadelHttpRequest {
        val id = ByteArray(16)
        RANDOM.nextBytes(id)
        val claims =
            Json.of(
                "htm",
                request.method,
                "htu",
                Targets.canonical(request.url),
                "iat",
                clock.now().epochSecond,
                "jti",
                Bytes.base64Url(id),
                "nonce",
                if (nonce.isNullOrEmpty()) null else nonce,
                "ath",
                token?.let { Bytes.sha256Url(it.reveal()) },
            )
        val signed =
            ZitadelJwt(clock).sign(claims, signer, Json.of("typ", "dpop+jwt", "jwk", key.jwk))
        val out = request.withHeader("dpop", signed)
        return if (token == null) out else out.withHeader("authorization", "DPoP " + token.reveal())
    }

    private companion object {
        val RANDOM = SecureRandom()
    }
}
