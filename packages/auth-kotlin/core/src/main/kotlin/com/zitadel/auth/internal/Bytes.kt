package com.zitadel.auth.internal

import java.io.ByteArrayOutputStream
import java.nio.ByteBuffer
import java.nio.charset.CharacterCodingException
import java.nio.charset.CodingErrorAction
import java.nio.charset.StandardCharsets
import java.security.GeneralSecurityException
import java.security.MessageDigest
import java.util.Base64
import javax.crypto.Mac
import javax.crypto.spec.SecretKeySpec

/**
 * Encodings and hashes on bytes and text, with UTF-8 set explicitly everywhere. It is not part of
 * the public API.
 */
object Bytes {
    private val BASE64_URL = Regex("[A-Za-z0-9_-]*+")

    /** The UTF-8 bytes of a text. It never throws for a text of valid Unicode. */
    fun utf8(value: String): ByteArray = value.toByteArray(StandardCharsets.UTF_8)

    /** The unpadded base64url text of bytes, as JWTs and cookies write it. */
    fun base64Url(value: ByteArray): String =
        Base64.getUrlEncoder().withoutPadding().encodeToString(value)

    /** The unpadded base64url text of the UTF-8 bytes of a text. */
    fun base64Url(value: String): String = base64Url(utf8(value))

    /**
     * The bytes of canonical unpadded base64url. A text with padding, a character outside the
     * alphabet, or a text that does not re-encode to itself throws an [IllegalArgumentException],
     * so that one value has one text.
     */
    fun fromBase64Url(value: String?): ByteArray {
        if (value == null || !BASE64_URL.matches(value)) {
            throw IllegalArgumentException("not base64url")
        }
        val bytes = Base64.getUrlDecoder().decode(value)
        if (base64Url(bytes) != value) {
            throw IllegalArgumentException("not base64url")
        }
        return bytes
    }

    /**
     * The text of UTF-8 bytes. Bytes that are not UTF-8 throw an [IllegalArgumentException]. A byte
     * order mark is kept.
     */
    fun strictUtf8(value: ByteArray): String =
        try {
            StandardCharsets.UTF_8.newDecoder()
                .onMalformedInput(CodingErrorAction.REPORT)
                .onUnmappableCharacter(CodingErrorAction.REPORT)
                .decode(ByteBuffer.wrap(value))
                .toString()
        } catch (e: CharacterCodingException) {
            throw IllegalArgumentException("not UTF-8", e)
        }

    /** The bytes of all the parts, one after another. It never throws. */
    fun concat(vararg parts: ByteArray): ByteArray {
        val out = ByteArrayOutputStream(parts.sumOf { it.size })
        for (part in parts) {
            out.writeBytes(part)
        }
        return out.toByteArray()
    }

    /**
     * The digest of the bytes with the named algorithm. An unknown algorithm throws an
     * [IllegalStateException], because the JDK must provide every algorithm that the library names.
     */
    fun digest(algorithm: String, value: ByteArray): ByteArray =
        try {
            MessageDigest.getInstance(algorithm).digest(value)
        } catch (e: GeneralSecurityException) {
            throw IllegalStateException(e)
        }

    /** The SHA-256 digest of the bytes. */
    fun sha256(value: ByteArray): ByteArray = digest("SHA-256", value)

    /** The base64url text of the SHA-256 digest of the UTF-8 bytes of a text. */
    fun sha256Url(value: String): String = base64Url(sha256(utf8(value)))

    /**
     * The HMAC-SHA256 of the data under the key. An empty key throws an [IllegalArgumentException]
     * from the JDK.
     */
    fun hmacSha256(key: ByteArray, data: ByteArray): ByteArray =
        try {
            val mac = Mac.getInstance("HmacSHA256")
            mac.init(SecretKeySpec(key, "HmacSHA256"))
            mac.doFinal(data)
        } catch (e: GeneralSecurityException) {
            throw IllegalStateException(e)
        }

    /**
     * Whether two byte arrays hold the same bytes, compared in constant time for secrets and MACs.
     * It never throws.
     */
    fun constantTimeEquals(a: ByteArray, b: ByteArray): Boolean = MessageDigest.isEqual(a, b)

    /**
     * Whether two texts hold the same UTF-8 bytes, compared in constant time for secrets. It never
     * throws.
     */
    fun constantTimeEquals(a: String, b: String): Boolean = constantTimeEquals(utf8(a), utf8(b))
}
