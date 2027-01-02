package com.zitadel.auth.jose

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import java.nio.ByteBuffer
import java.security.GeneralSecurityException
import java.security.PrivateKey
import java.security.interfaces.RSAPrivateKey
import java.security.spec.MGF1ParameterSpec
import javax.crypto.Cipher
import javax.crypto.KeyAgreement
import javax.crypto.spec.GCMParameterSpec
import javax.crypto.spec.OAEPParameterSpec
import javax.crypto.spec.PSource
import javax.crypto.spec.SecretKeySpec

/**
 * Opens a JWE with a PEM private key: `RSA-OAEP-256` with an RSA key of at least 2048 bits, or
 * `ECDH-ES+A256KW` with a P-256 key, each with `A256GCM`. A token with another algorithm, another
 * encryption, a critical header, a compressed payload or a wrong part length is refused with the
 * code `token_invalid`, and the key is never printed.
 */
class ZitadelPemDecrypter(pem: String?, private val algorithm: String = RSA_OAEP_256) :
    ZitadelDecrypter {
    private val key: PrivateKey

    init {
        if (
            pem == null ||
                !pem.contains("PRIVATE KEY") ||
                (algorithm != RSA_OAEP_256 && algorithm != ECDH_ES_A256KW)
        ) {
            throw ZitadelAuthException.config("decrypter")
        }
        key = loadDecryptionKey(pem, algorithm)
    }

    /**
     * The plaintext of the compact JWE. The five parts are read in order, the header is
     * authenticated as the additional data, and any failure throws `token_invalid` without the
     * cause text in the message.
     */
    override fun decrypt(token: String): String {
        try {
            val parts = unpadded(token).split(".")
            if (parts.size != 5) {
                throw IllegalArgumentException("malformed")
            }
            val head = Bytes.fromBase64Url(parts[0])
            val wrapped = Bytes.fromBase64Url(parts[1])
            val iv = Bytes.fromBase64Url(parts[2])
            val ciphertext = Bytes.fromBase64Url(parts[3])
            val tag = Bytes.fromBase64Url(parts[4])
            val header = Json.`object`(Bytes.strictUtf8(head))
            if (
                header.containsKey("crit") ||
                    header.containsKey("zip") ||
                    "A256GCM" != header["enc"] ||
                    iv.size != 12 ||
                    tag.size != 16
            ) {
                throw IllegalArgumentException("header")
            }
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.DECRYPT_MODE, contentKey(header, wrapped), GCMParameterSpec(128, iv))
            cipher.updateAAD(Bytes.utf8(parts[0]))
            return Bytes.strictUtf8(cipher.doFinal(Bytes.concat(ciphertext, tag)))
        } catch (e: GeneralSecurityException) {
            throw ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID, e)
        } catch (e: IllegalArgumentException) {
            throw ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID, e)
        }
    }

    private fun contentKey(header: Map<String, Any?>, wrapped: ByteArray): SecretKeySpec {
        if (RSA_OAEP_256 == header["alg"] && algorithm == RSA_OAEP_256) {
            val rsa = Cipher.getInstance("RSA/ECB/OAEPPadding")
            rsa.init(
                Cipher.DECRYPT_MODE,
                key,
                OAEPParameterSpec(
                    "SHA-256",
                    "MGF1",
                    MGF1ParameterSpec.SHA256,
                    PSource.PSpecified.DEFAULT,
                ),
            )
            val raw = rsa.doFinal(wrapped)
            if (raw.size != 32) {
                throw GeneralSecurityException("content key")
            }
            return SecretKeySpec(raw, "AES")
        }
        val epk = Json.map(header["epk"])
        if (
            ECDH_ES_A256KW != header["alg"] ||
                algorithm != ECDH_ES_A256KW ||
                "EC" != epk["kty"] ||
                "P-256" != epk["crv"] ||
                epk.containsKey("d") ||
                Keys.bytes(epk, "x").size != 32 ||
                Keys.bytes(epk, "y").size != 32 ||
                wrapped.size != 40
        ) {
            throw GeneralSecurityException("algorithm")
        }
        val peer = Keys.publicKey(epk)
        val agreement = KeyAgreement.getInstance("ECDH")
        agreement.init(key)
        agreement.doPhase(peer, true)
        val input =
            Bytes.concat(
                number(1),
                agreement.generateSecret(),
                sized(Bytes.utf8(ECDH_ES_A256KW)),
                sized(party(header, "apu")),
                sized(party(header, "apv")),
                number(256),
            )
        val unwrap = Cipher.getInstance("AESWrap")
        unwrap.init(Cipher.UNWRAP_MODE, SecretKeySpec(Bytes.sha256(input), "AES"))
        return SecretKeySpec(unwrap.unwrap(wrapped, "AES", Cipher.SECRET_KEY).encoded, "AES")
    }

    /** Prints only the type, because the private key must never reach a log. */
    override fun toString(): String = "ZitadelPemDecrypter"

    private companion object {
        const val RSA_OAEP_256 = "RSA-OAEP-256"
        const val ECDH_ES_A256KW = "ECDH-ES+A256KW"

        fun loadDecryptionKey(pem: String, algorithm: String): PrivateKey {
            try {
                val rsa = algorithm == RSA_OAEP_256
                val key = Keys.privateKey(pem, if (rsa) "RSA" else "EC")
                if (key is RSAPrivateKey && key.modulus.bitLength() < 2048) {
                    throw GeneralSecurityException("RSA key is too short")
                }
                if (!rsa && "P-256" != Keys.publicJwk(key)["crv"]) {
                    throw GeneralSecurityException("curve")
                }
                return key
            } catch (e: GeneralSecurityException) {
                throw ZitadelAuthException.config("decrypter", e)
            } catch (e: IllegalArgumentException) {
                throw ZitadelAuthException.config("decrypter", e)
            }
        }

        /**
         * Removes only the four characters of white space at each end, as in each Zitadel library.
         */
        fun unpadded(token: String): String {
            val space = " \t\r\n"
            var start = 0
            var end = token.length
            while (start < end && space.indexOf(token[start]) >= 0) {
                start++
            }
            while (end > start && space.indexOf(token[end - 1]) >= 0) {
                end--
            }
            return token.substring(start, end)
        }

        fun number(value: Int): ByteArray = ByteBuffer.allocate(4).putInt(value).array()

        fun sized(value: ByteArray): ByteArray = Bytes.concat(number(value.size), value)

        fun party(header: Map<String, Any?>, name: String): ByteArray =
            if (header.containsKey(name)) Keys.bytes(header, name) else ByteArray(0)
    }
}
