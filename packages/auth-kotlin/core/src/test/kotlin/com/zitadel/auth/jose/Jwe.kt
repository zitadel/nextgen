package com.zitadel.auth.jose

import java.nio.ByteBuffer
import java.nio.charset.StandardCharsets
import java.security.GeneralSecurityException
import java.security.KeyPair
import java.security.PrivateKey
import java.security.PublicKey
import java.security.spec.MGF1ParameterSpec
import javax.crypto.Cipher
import javax.crypto.KeyAgreement
import javax.crypto.Mac
import javax.crypto.spec.GCMParameterSpec
import javax.crypto.spec.IvParameterSpec
import javax.crypto.spec.OAEPParameterSpec
import javax.crypto.spec.PSource
import javax.crypto.spec.SecretKeySpec

/**
 * A builder of compact JWE tokens for the tests. It seals a fixed plaintext under a fresh key, so
 * that each vector is made when the test runs. The header function receives the ephemeral key pair
 * of an agreement, or null for RSA.
 */
class Jwe
private constructor(
    private val algorithm: String,
    private val encryption: String,
    private val recipient: PublicKey,
    private val headerFor: (KeyPair?) -> String,
    private val message: ByteArray,
    private val contentKey: Int,
    private val initialValue: Int,
    private val tag: Int,
    private val apu: ByteArray,
    private val apv: ByteArray,
) {
    /**
     * The builder for a token with the given header text, the plaintext `hello`, and the lengths of
     * the encryption.
     */
    companion object {
        fun of(algorithm: String, encryption: String, recipient: PublicKey, header: String): Jwe =
            Jwe(
                algorithm,
                encryption,
                recipient,
                { _ -> header },
                "hello".toByteArray(StandardCharsets.UTF_8),
                if ("A128GCM" == encryption) 16 else 32,
                12,
                16,
                ByteArray(0),
                ByteArray(0),
            )
    }

    /** A copy with the header function replaced. */
    fun header(other: (KeyPair?) -> String): Jwe =
        Jwe(
            algorithm,
            encryption,
            recipient,
            other,
            message,
            contentKey,
            initialValue,
            tag,
            apu,
            apv,
        )

    /** A copy with the plaintext replaced. */
    fun plaintext(other: ByteArray): Jwe =
        Jwe(
            algorithm,
            encryption,
            recipient,
            headerFor,
            other,
            contentKey,
            initialValue,
            tag,
            apu,
            apv,
        )

    /** A copy with the content key, initial value and tag lengths replaced, in bytes. */
    fun sizes(key: Int, iv: Int, tagLength: Int): Jwe =
        Jwe(algorithm, encryption, recipient, headerFor, message, key, iv, tagLength, apu, apv)

    /** A copy with the apu and apv parties replaced by the UTF-8 bytes of the names. */
    fun parties(first: String, second: String): Jwe =
        Jwe(
            algorithm,
            encryption,
            recipient,
            headerFor,
            message,
            contentKey,
            initialValue,
            tag,
            first.toByteArray(StandardCharsets.UTF_8),
            second.toByteArray(StandardCharsets.UTF_8),
        )

    /**
     * The compact token. Any failure of the JDK throws an [IllegalStateException], because a vector
     * must always seal.
     */
    fun seal(): String =
        try {
            sealed()
        } catch (e: GeneralSecurityException) {
            throw IllegalStateException(e)
        }

    private fun sealed(): String {
        val ephemeral: KeyPair? =
            if (algorithm.startsWith("ECDH")) TestKeys.ec("secp256r1") else null
        var key = TestKeys.random(contentKey)
        var wrapped = ByteArray(0)
        if ("ECDH-ES" == algorithm) {
            key = derive(checkNotNull(ephemeral).getPrivate(), encryption, contentKey)
        } else if ("ECDH-ES+A256KW" == algorithm) {
            val cipher = Cipher.getInstance("AESWrap")
            cipher.init(
                Cipher.WRAP_MODE,
                SecretKeySpec(derive(checkNotNull(ephemeral).getPrivate(), algorithm, 32), "AES"),
            )
            wrapped = cipher.wrap(SecretKeySpec(key, "AES"))
        } else if ("RSA1_5" == algorithm) {
            val cipher = Cipher.getInstance("RSA/ECB/PKCS1Padding")
            cipher.init(Cipher.ENCRYPT_MODE, recipient)
            wrapped = cipher.doFinal(key)
        } else {
            val cipher = Cipher.getInstance("RSA/ECB/OAEPPadding")
            cipher.init(
                Cipher.ENCRYPT_MODE,
                recipient,
                OAEPParameterSpec(
                    "SHA-256",
                    "MGF1",
                    MGF1ParameterSpec.SHA256,
                    PSource.PSpecified.DEFAULT,
                ),
            )
            wrapped = cipher.doFinal(key)
        }
        val protectedHeader = TestKeys.base64(headerFor(ephemeral))
        val aad = protectedHeader.toByteArray(StandardCharsets.US_ASCII)
        var iv = TestKeys.random(initialValue)
        val body: ByteArray
        val code: ByteArray
        if ("A128CBC-HS256" == encryption) {
            iv = TestKeys.random(16)
            val cipher = Cipher.getInstance("AES/CBC/PKCS5Padding")
            cipher.init(
                Cipher.ENCRYPT_MODE,
                SecretKeySpec(key.copyOfRange(16, 32), "AES"),
                IvParameterSpec(iv),
            )
            body = cipher.doFinal(message)
            val data =
                ByteBuffer.allocate(aad.size + iv.size + body.size + 8)
                    .put(aad)
                    .put(iv)
                    .put(body)
                    .putLong(aad.size * 8L)
                    .array()
            code = hmacSha256(key.copyOf(16), data).copyOf(16)
        } else {
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(
                Cipher.ENCRYPT_MODE,
                SecretKeySpec(key, "AES"),
                GCMParameterSpec(tag * 8, iv),
            )
            cipher.updateAAD(aad)
            val sealed = cipher.doFinal(message)
            body = sealed.copyOf(sealed.size - tag)
            code = sealed.copyOfRange(sealed.size - tag, sealed.size)
        }
        return listOf(
                protectedHeader,
                TestKeys.base64(wrapped),
                TestKeys.base64(iv),
                TestKeys.base64(body),
                TestKeys.base64(code),
            )
            .joinToString(".")
    }

    private fun derive(ephemeral: PrivateKey, name: String, length: Int): ByteArray {
        val agreement = KeyAgreement.getInstance("ECDH")
        agreement.init(ephemeral)
        agreement.doPhase(recipient, true)
        val secret = agreement.generateSecret()
        val label = name.toByteArray(StandardCharsets.US_ASCII)
        val digest = java.security.MessageDigest.getInstance("SHA-256")
        val data =
            ByteBuffer.allocate(4 + secret.size + 4 + label.size + 4 + apu.size + 4 + apv.size + 4)
                .putInt(1)
                .put(secret)
                .putInt(label.size)
                .put(label)
                .putInt(apu.size)
                .put(apu)
                .putInt(apv.size)
                .put(apv)
                .putInt(length * 8)
                .array()
        return digest.digest(data).copyOf(length)
    }

    private fun hmacSha256(key: ByteArray, data: ByteArray): ByteArray {
        val mac = Mac.getInstance("HmacSHA256")
        mac.init(SecretKeySpec(key, "HmacSHA256"))
        return mac.doFinal(data)
    }
}
