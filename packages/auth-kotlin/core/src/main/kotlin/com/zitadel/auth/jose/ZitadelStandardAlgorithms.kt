package com.zitadel.auth.jose

import java.security.GeneralSecurityException
import java.security.Signature
import java.security.spec.MGF1ParameterSpec
import java.security.spec.PSSParameterSpec

/**
 * The signature types of the library: RS256, PS256, ES256, ES384 and EdDSA. `none` and HMAC are
 * never accepted, and no other name is added here. A key of another type, another curve or another
 * length is refused before the signature is read.
 */
object ZitadelStandardAlgorithms {
    private class Standard(override val name: String) : ZitadelAlgorithm {
        override fun verify(key: ZitadelPublicKey, data: ByteArray, signature: ByteArray): Boolean {
            if (name != key.algorithm) {
                return false
            }
            return try {
                val jwk = LinkedHashMap(key.jwk)
                jwk.remove("alg")
                jwk.remove("use")
                jwk.remove("key_ops")
                if (!Keys.usable(jwk) || family(name) != jwk["kty"] || !curveFits(jwk["crv"])) {
                    return false
                }
                val length =
                    when (name) {
                        "ES256" -> 64
                        "ES384" -> 96
                        else -> 0
                    }
                if (length != 0 && signature.size != length) {
                    return false
                }
                val verifier = ZitadelStandardAlgorithms.signature(name)
                verifier.initVerify(Keys.publicKey(jwk))
                verifier.update(data)
                verifier.verify(signature)
            } catch (e: GeneralSecurityException) {
                false
            } catch (e: IllegalArgumentException) {
                false
            }
        }

        private fun curveFits(crv: Any?): Boolean =
            when (name) {
                "ES256" -> "P-256" == crv
                "ES384" -> "P-384" == crv
                "EdDSA" -> "Ed25519" == crv
                else -> true
            }
    }

    private val ALL: List<ZitadelAlgorithm> =
        listOf(
            Standard("RS256"),
            Standard("PS256"),
            Standard("ES256"),
            Standard("ES384"),
            Standard("EdDSA"),
        )

    /** The five standard signature types, in the order RS256, PS256, ES256, ES384 and EdDSA. */
    fun all(): List<ZitadelAlgorithm> = ALL

    internal fun family(name: String): String =
        when (name) {
            "RS256",
            "PS256" -> "RSA"
            "ES256",
            "ES384" -> "EC"
            else -> "OKP"
        }

    internal fun signature(name: String): Signature =
        when (name) {
            "RS256" -> Signature.getInstance("SHA256withRSA")
            "PS256" -> {
                val pss = Signature.getInstance("RSASSA-PSS")
                pss.setParameter(
                    PSSParameterSpec("SHA-256", "MGF1", MGF1ParameterSpec.SHA256, 32, 1),
                )
                pss
            }
            "ES256" -> Signature.getInstance("SHA256withECDSAinP1363Format")
            "ES384" -> Signature.getInstance("SHA384withECDSAinP1363Format")
            "EdDSA" -> Signature.getInstance("Ed25519")
            else -> throw GeneralSecurityException("algorithm")
        }
}
