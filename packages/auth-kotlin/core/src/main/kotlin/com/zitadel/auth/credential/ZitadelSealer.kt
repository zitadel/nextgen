package com.zitadel.auth.credential

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.internal.Bytes
import java.nio.charset.StandardCharsets
import java.security.GeneralSecurityException
import java.security.SecureRandom
import javax.crypto.Cipher
import javax.crypto.spec.GCMParameterSpec
import javax.crypto.spec.SecretKeySpec

/**
 * Seals text with AES-256-GCM as `base64url(0x01 || nonce(12) || ciphertext and tag)`. The key is
 * derived from a secret with HKDF-SHA256 for the purpose, and the purpose is also bound as the
 * associated data. The first secret seals, and every secret can open, so a secret can be rotated.
 * The format is shared by all Zitadel auth libraries. A list that is null or empty, or a secret
 * shorter than 32 UTF-8 bytes, is refused with a configuration error for the field `secrets`.
 */
class ZitadelSealer(secrets: List<ZitadelSecret>?) {
    private val secrets: List<ZitadelSecret> = checkedSecrets(secrets)

    /**
     * The sealed text of the plain text for the purpose. A fresh random nonce is used for every
     * call, so the same plain text seals to a different value each time.
     */
    fun seal(purpose: String, plain: String): String {
        val nonce = ByteArray(NONCE_SIZE)
        random.nextBytes(nonce)
        return try {
            val sealed =
                cipher(Cipher.ENCRYPT_MODE, secrets[0], purpose, nonce).doFinal(Bytes.utf8(plain))
            Bytes.base64Url(Bytes.concat(byteArrayOf(1), nonce, sealed))
        } catch (e: GeneralSecurityException) {
            throw IllegalStateException(e)
        }
    }

    /**
     * The plain text, or null if the value is not valid base64url, has the wrong version or length,
     * or was not sealed for this purpose by one of the secrets. A bad value never throws.
     */
    fun open(purpose: String, value: String?): String? {
        val raw =
            try {
                Bytes.fromBase64Url(value)
            } catch (e: IllegalArgumentException) {
                return null
            }
        if (raw.size < MINIMUM_SIZE || raw[0].toInt() != VERSION) {
            return null
        }
        for (secret in secrets) {
            try {
                val cipher =
                    cipher(Cipher.DECRYPT_MODE, secret, purpose, raw.copyOfRange(1, 1 + NONCE_SIZE))
                return String(
                    cipher.doFinal(raw, 1 + NONCE_SIZE, raw.size - 1 - NONCE_SIZE),
                    StandardCharsets.UTF_8,
                )
            } catch (e: GeneralSecurityException) {
                continue
            }
        }
        return null
    }

    companion object {
        private const val NONCE_SIZE = 12
        private const val VERSION = 1
        private const val MINIMUM_SIZE = 29
        private const val MINIMUM_SECRET_BYTES = 32
        private val random = SecureRandom()

        private fun checkedSecrets(secrets: List<ZitadelSecret>?): List<ZitadelSecret> {
            val short = secrets?.any { Bytes.utf8(it.reveal()).size < MINIMUM_SECRET_BYTES } ?: true
            if (secrets == null || secrets.isEmpty() || short) {
                throw ZitadelAuthException.config("secrets")
            }
            return secrets.toList()
        }

        private fun cipher(
            mode: Int,
            secret: ZitadelSecret,
            purpose: String,
            nonce: ByteArray,
        ): Cipher {
            val prk = Bytes.hmacSha256(ByteArray(MINIMUM_SECRET_BYTES), Bytes.utf8(secret.reveal()))
            val key =
                Bytes.hmacSha256(
                    prk,
                    Bytes.concat(Bytes.utf8("zitadel/v1/$purpose"), byteArrayOf(1)),
                )
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(mode, SecretKeySpec(key, "AES"), GCMParameterSpec(128, nonce))
            cipher.updateAAD(Bytes.utf8(purpose))
            return cipher
        }
    }
}
