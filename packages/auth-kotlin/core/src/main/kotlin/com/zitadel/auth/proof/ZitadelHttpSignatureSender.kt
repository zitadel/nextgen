package com.zitadel.auth.proof

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.jose.ZitadelSigner
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttpRequest
import java.security.SecureRandom
import java.util.Base64

/**
 * Signs requests with HTTP message signatures, RFC 9421. The signature covers the method, the
 * authority, the path and the query, and the authorization header when a token is sent. A request
 * with a body, or with a method that carries one, also covers a content digest. The signature
 * parameters carry the creation time, the key ID, the algorithm, a nonce and an optional tag. A
 * body above [Signatures.MAX_BODY] bytes is refused, and a signer that fails throws
 * `credential_failed`.
 */
class ZitadelHttpSignatureSender(
    signer: ZitadelSigner?,
    private val tag: String?,
    clock: ZitadelClock?,
) : ZitadelProofSender {
    private val signer: ZitadelSigner = signer ?: throw ZitadelAuthException.config("signer")
    private val clock: ZitadelClock = clock ?: ZitadelClock.SYSTEM

    /** A sender without a tag that reads the system clock. */
    constructor(signer: ZitadelSigner?) : this(signer, null, null)

    /**
     * A copy of the request with the `Signature-Input` and `Signature` headers. A token is sent as
     * a bearer `Authorization` header and is covered by the signature. The nonce is random when
     * none is given. The algorithm is taken from the signer's key, and a key that is not one of the
     * supported algorithms throws a configuration failure.
     */
    override fun prove(
        request: ZitadelHttpRequest,
        token: ZitadelAccessToken?,
        nonce: String?,
    ): ZitadelHttpRequest {
        if (request.body.size > Signatures.MAX_BODY) {
            throw Signatures.invalid()
        }
        var out = request
        val names = mutableListOf("@method", "@authority", "@path", "@query")
        if (token != null) {
            out = out.withHeader("authorization", "Bearer " + token.reveal())
            names.add("authorization")
        }
        if (request.body.isNotEmpty() || Signatures.WITH_BODY.contains(request.method)) {
            out = out.withHeader("content-digest", Signatures.contentDigest(request.body))
            names.add("content-digest")
        }
        val key = signer.publicKey
        val algorithm =
            when (key.algorithm) {
                "RS256" -> "rsa-v1_5-sha256"
                "ES256" -> "ecdsa-p256-sha256"
                "ES384" -> "ecdsa-p384-sha384"
                "EdDSA" -> "ed25519"
                else -> throw ZitadelAuthException.config("signer")
            }
        val once = if (nonce.isNullOrEmpty()) randomNonce() else nonce
        val params =
            "(" +
                names.joinToString(" ") { Json.write(it) } +
                ");created=" +
                clock.now().epochSecond +
                ";keyid=" +
                Json.write(key.keyId?.value ?: "") +
                ";alg=" +
                Json.write(algorithm) +
                ";nonce=" +
                Json.write(once) +
                (tag?.let { ";tag=" + Json.write(it) } ?: "")
        val signed =
            Signatures.base(out, names, params)
                ?: throw ZitadelAuthException(ZitadelErrorCode.CREDENTIAL_FAILED)
        val signature =
            try {
                signer.sign(signed)
            } catch (e: RuntimeException) {
                throw ZitadelAuthException(ZitadelErrorCode.CREDENTIAL_FAILED, e)
            }
        return out.withHeader("signature-input", "sig1=" + params)
            .withHeader("signature", "sig1=:" + Base64.getEncoder().encodeToString(signature) + ":")
    }

    private fun randomNonce(): String {
        val random = ByteArray(16)
        RANDOM.nextBytes(random)
        return Bytes.base64Url(random)
    }

    private companion object {
        val RANDOM = SecureRandom()
    }
}
