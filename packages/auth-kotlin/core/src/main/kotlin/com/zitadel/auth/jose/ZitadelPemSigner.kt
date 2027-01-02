package com.zitadel.auth.jose

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.identifier.ZitadelKeyId
import java.security.GeneralSecurityException
import java.security.PrivateKey
import java.util.Collections

/**
 * A signer from a PEM private key, PKCS#8 or PKCS#1 RSA, for RS256, PS256, ES256, ES384 or EdDSA. A
 * wrong key or an unsupported curve fails at construction with a configuration error for the field
 * `signer`, and the key is never in the message. The private key is never printed.
 */
open class ZitadelPemSigner(pem: String?, algorithm: String, keyId: ZitadelKeyId?) : ZitadelSigner {
    private val algorithm: String
    private val key: PrivateKey
    final override val publicKey: ZitadelPublicKey

    init {
        if (pem == null || !pem.contains("PRIVATE KEY") || algorithm !in SIGNING) {
            throw ZitadelAuthException.config("signer")
        }
        this.algorithm = algorithm
        val loaded = loadSigner(pem, algorithm, keyId)
        key = loaded.first
        publicKey = loaded.second
    }

    /** A signer for RS256 with no key ID. The PEM text is read as in the main constructor. */
    constructor(pem: String) : this(pem, "RS256", null)

    override fun sign(data: ByteArray): ByteArray {
        try {
            val signature = ZitadelStandardAlgorithms.signature(algorithm)
            signature.initSign(key)
            signature.update(data)
            return signature.sign()
        } catch (e: GeneralSecurityException) {
            throw ZitadelAuthException.config("signer", e)
        }
    }

    /** Prints only the type, because the private key must never reach a log. */
    override fun toString(): String = "ZitadelPemSigner"

    private companion object {
        val SIGNING = listOf("RS256", "PS256", "ES256", "ES384", "EdDSA")

        fun loadSigner(
            pem: String,
            algorithm: String,
            keyId: ZitadelKeyId?,
        ): Pair<PrivateKey, ZitadelPublicKey> {
            try {
                val family =
                    when (algorithm) {
                        "RS256",
                        "PS256" -> "RSA"
                        "ES256",
                        "ES384" -> "EC"
                        else -> "Ed25519"
                    }
                val key = Keys.privateKey(pem, family)
                val jwk = Keys.publicJwk(key)
                val crv =
                    when (algorithm) {
                        "ES256" -> "P-256"
                        "ES384" -> "P-384"
                        else -> null
                    }
                if (crv != null && crv != jwk["crv"]) {
                    throw GeneralSecurityException("curve")
                }
                jwk["alg"] = algorithm
                return Pair(
                    key,
                    ZitadelPublicKey(Collections.unmodifiableMap(jwk), algorithm, keyId),
                )
            } catch (e: GeneralSecurityException) {
                throw ZitadelAuthException.config("signer", e)
            } catch (e: IllegalArgumentException) {
                throw ZitadelAuthException.config("signer", e)
            }
        }
    }
}
