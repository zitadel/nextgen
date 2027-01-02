package com.zitadel.auth.jose

import java.math.BigInteger
import java.nio.charset.StandardCharsets
import java.security.KeyPair
import java.security.KeyPairGenerator
import java.security.PrivateKey
import java.security.PublicKey
import java.security.SecureRandom
import java.security.Signature
import java.security.interfaces.ECPublicKey
import java.security.spec.ECGenParameterSpec
import java.util.Base64

/**
 * Throwaway keys for the jose tests. Every key is generated when a test runs, and no private key
 * literal is written in the source.
 */
object TestKeys {
    /** A new RSA key pair of the given size. */
    fun rsa(bits: Int): KeyPair {
        val generator = KeyPairGenerator.getInstance("RSA")
        generator.initialize(bits)
        return generator.generateKeyPair()
    }

    /** A new EC key pair on the named curve. */
    fun ec(curve: String): KeyPair {
        val generator = KeyPairGenerator.getInstance("EC")
        generator.initialize(ECGenParameterSpec(curve))
        return generator.generateKeyPair()
    }

    /** The PKCS#8 PEM text of the private key of the pair. */
    fun pem(pair: KeyPair): String =
        "-----BEGIN PRIVATE KEY-----\n" +
            Base64.getMimeEncoder().encodeToString(pair.getPrivate().encoded) +
            "\n-----END PRIVATE KEY-----\n"

    /** The PEM text of a new P-256 private key. */
    fun pem(): String = pem(ec("secp256r1"))

    /** The unpadded base64url text of the bytes. */
    fun base64(bytes: ByteArray): String =
        Base64.getUrlEncoder().withoutPadding().encodeToString(bytes)

    /** The unpadded base64url text of the UTF-8 bytes of the text. */
    fun base64(text: String): String = base64(text.toByteArray(StandardCharsets.UTF_8))

    /** The base64url text of the value, padded on the left with zeros to the length. */
    fun number(value: BigInteger, length: Int): String {
        val bytes = value.toByteArray()
        val fixed = ByteArray(length)
        val taken = minOf(bytes.size, length)
        System.arraycopy(bytes, bytes.size - taken, fixed, length - taken, taken)
        return base64(fixed)
    }

    /** The public JWK of an EC key with its curve and coordinates. */
    fun ecJwk(key: PublicKey): MutableMap<String, Any?> {
        val ec = key as? ECPublicKey ?: throw IllegalStateException("not an EC key")
        val point = ec.w
        val length = (ec.params.curve.field.fieldSize + 7) / 8
        val jwk = LinkedHashMap<String, Any?>()
        jwk["kty"] = "EC"
        jwk["crv"] = if (length == 32) "P-256" else "P-384"
        jwk["x"] = number(point.affineX, length)
        jwk["y"] = number(point.affineY, length)
        return jwk
    }

    /**
     * A compact JWS over the header and claims, signed with the key and the named Java algorithm.
     */
    fun sign(key: PrivateKey, algorithm: String, header: String, claims: String): String {
        val input = base64(header) + "." + base64(claims)
        val signature = Signature.getInstance(algorithm)
        signature.initSign(key)
        signature.update(input.toByteArray(StandardCharsets.US_ASCII))
        return input + "." + base64(signature.sign())
    }

    /** Random bytes of the given length from a secure source. */
    fun random(length: Int): ByteArray {
        val bytes = ByteArray(length)
        SecureRandom().nextBytes(bytes)
        return bytes
    }

    /**
     * An ES256 signer with a fresh P-256 key and no key ID, used where a test needs a working
     * signer.
     */
    fun signer(): ZitadelPemSigner = ZitadelPemSigner(pem(), "ES256", null)
}
