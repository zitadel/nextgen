package com.zitadel.auth.jose

import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import java.io.ByteArrayOutputStream
import java.math.BigInteger
import java.security.AlgorithmParameters
import java.security.GeneralSecurityException
import java.security.KeyFactory
import java.security.KeyPairGenerator
import java.security.MessageDigest
import java.security.PrivateKey
import java.security.PublicKey
import java.security.SecureRandom
import java.security.interfaces.ECPrivateKey
import java.security.interfaces.EdECPrivateKey
import java.security.interfaces.EdECPublicKey
import java.security.interfaces.RSAPrivateCrtKey
import java.security.spec.ECFieldFp
import java.security.spec.ECGenParameterSpec
import java.security.spec.ECParameterSpec
import java.security.spec.ECPoint
import java.security.spec.ECPublicKeySpec
import java.security.spec.EdECPoint
import java.security.spec.EdECPublicKeySpec
import java.security.spec.NamedParameterSpec
import java.security.spec.PKCS8EncodedKeySpec
import java.security.spec.RSAPublicKeySpec
import java.util.Base64

/**
 * Reads JWK and PEM keys with the key factories of the JDK. It is not part of the public API, and
 * it refuses every key form that the Java library refuses: a private member in a public key, a
 * coordinate of the wrong length, an RSA key below 2048 bits in signing and decryption, and a point
 * that is not on its curve.
 */
internal object Keys {
    private val PRIVATE = listOf("d", "p", "q", "dp", "dq", "qi", "oth", "k")

    /**
     * True for a public key in the one form that each Zitadel library reads: no private member,
     * canonical base64url, coordinates of the length of the curve and an RSA exponent that is odd,
     * from 3 up to the largest signed 32-bit number. A value that is not of that form answers
     * false.
     */
    fun usable(jwk: Map<String, Any?>): Boolean {
        if (PRIVATE.any { jwk.containsKey(it) }) {
            return false
        }
        return try {
            val kty = jwk["kty"]
            if ("RSA" == kty) {
                val e = number(jwk, "e")
                bytes(jwk, "n").isNotEmpty() &&
                    e >= BigInteger.valueOf(3) &&
                    e.bitLength() <= 31 &&
                    e.testBit(0)
            } else if ("EC" == kty) {
                val length = coordinate(Json.text(jwk["crv"]))
                bytes(jwk, "x").size == length && bytes(jwk, "y").size == length
            } else {
                "OKP" == kty && bytes(jwk, "x").size == 32
            }
        } catch (e: IllegalArgumentException) {
            false
        }
    }

    private fun coordinate(curve: String?): Int =
        when (curve) {
            "P-256" -> 32
            "P-384" -> 48
            "P-521" -> 66
            else -> -1
        }

    /**
     * The bytes of a member that is canonical base64url text. A member that is missing or not text
     * throws an [IllegalArgumentException].
     */
    fun bytes(jwk: Map<String, Any?>, name: String): ByteArray {
        val text = jwk[name] as? String ?: throw IllegalArgumentException("missing $name")
        return Bytes.fromBase64Url(text)
    }

    private fun number(jwk: Map<String, Any?>, name: String): BigInteger =
        BigInteger(1, bytes(jwk, name))

    /**
     * The parameters of a named curve. A curve other than P-256 and P-384 throws a
     * [GeneralSecurityException].
     */
    fun curve(crv: String?): ECParameterSpec {
        val parameters = AlgorithmParameters.getInstance("EC")
        val name =
            when (crv) {
                "P-256" -> "secp256r1"
                "P-384" -> "secp384r1"
                else -> throw GeneralSecurityException("curve")
            }
        parameters.init(ECGenParameterSpec(name))
        return parameters.getParameterSpec(ECParameterSpec::class.java)
    }

    /**
     * The public key of a JWK. An RSA key below 2048 bits, a point that is not on its curve and a
     * key type that is not RSA, EC or Ed25519 throw a [GeneralSecurityException].
     */
    fun publicKey(jwk: Map<String, Any?>): PublicKey {
        val kty = Json.text(jwk["kty"])
        if ("RSA" == kty) {
            val n = number(jwk, "n")
            if (n.bitLength() < 2048) {
                throw GeneralSecurityException("RSA key is too short")
            }
            return KeyFactory.getInstance("RSA")
                .generatePublic(RSAPublicKeySpec(n, number(jwk, "e")))
        }
        if ("EC" == kty) {
            val spec = curve(Json.text(jwk["crv"]))
            val x = number(jwk, "x")
            val y = number(jwk, "y")
            val field = spec.curve.field as? ECFieldFp ?: throw GeneralSecurityException("curve")
            val p = field.p
            val right = x.pow(3).add(spec.curve.a.multiply(x)).add(spec.curve.b).mod(p)
            if (x >= p || y >= p || y.pow(2).mod(p) != right) {
                throw GeneralSecurityException("point")
            }
            return KeyFactory.getInstance("EC").generatePublic(ECPublicKeySpec(ECPoint(x, y), spec))
        }
        if ("OKP" == kty && "Ed25519" == jwk["crv"]) {
            val raw = bytes(jwk, "x")
            if (raw.size != 32) {
                throw GeneralSecurityException("key")
            }
            val odd = (raw[31].toInt() and 0x80) != 0
            val big = ByteArray(32)
            for (i in 0 until 32) {
                big[i] = raw[31 - i]
            }
            big[0] = (big[0].toInt() and 0x7f).toByte()
            return KeyFactory.getInstance("Ed25519")
                .generatePublic(
                    EdECPublicKeySpec(
                        NamedParameterSpec.ED25519,
                        EdECPoint(odd, BigInteger(1, big)),
                    ),
                )
        }
        throw GeneralSecurityException("key type")
    }

    private fun der(tag: Int, vararg parts: ByteArray): ByteArray {
        val body = Bytes.concat(*parts)
        val out = ByteArrayOutputStream()
        out.write(tag)
        if (body.size >= 128) {
            val size = BigInteger.valueOf(body.size.toLong()).toByteArray()
            val from = if (size[0].toInt() == 0) 1 else 0
            out.write(128 + size.size - from)
            out.write(size, from, size.size - from)
        } else {
            out.write(body.size)
        }
        out.write(body)
        return out.toByteArray()
    }

    /**
     * The PKCS#8 bytes of a PEM private key. ZITADEL key files hold PKCS#1 RSA keys, which are
     * wrapped here in the PKCS#8 structure. Text that is not a PEM private key throws an
     * [IllegalArgumentException].
     */
    fun pkcs8(pem: String): ByteArray {
        val pkcs1 = pem.contains("BEGIN RSA PRIVATE KEY")
        if (!pkcs1 && !pem.contains("BEGIN PRIVATE KEY")) {
            throw IllegalArgumentException("not a private key")
        }
        val body = Base64.getDecoder().decode(Regex("-----[^-]+-----|\\s").replace(pem, ""))
        if (!pkcs1) {
            return body
        }
        val rsaOid =
            der(
                0x06,
                byteArrayOf(42, 134.toByte(), 72, 134.toByte(), 247.toByte(), 13, 1, 1, 1),
            )
        val rsa = der(0x30, rsaOid, der(0x05))
        return der(0x30, der(0x02, byteArrayOf(0)), rsa, der(0x04, body))
    }

    /** The private key of a PEM text, read with the key factory of the family. */
    fun privateKey(pem: String, family: String): PrivateKey =
        KeyFactory.getInstance(family).generatePrivate(PKCS8EncodedKeySpec(pkcs8(pem)))

    /**
     * The public members of a private key, as a JWK with no private member. A key of another type,
     * another curve or an RSA key below 2048 bits throws a [GeneralSecurityException].
     */
    fun publicJwk(key: PrivateKey): MutableMap<String, Any?> {
        if (key is RSAPrivateCrtKey) {
            if (key.modulus.bitLength() < 2048) {
                throw GeneralSecurityException("RSA key is too short")
            }
            return mutableMapOf(
                "kty" to "RSA",
                "n" to unsigned(key.modulus, 0),
                "e" to unsigned(key.publicExponent, 0),
            )
        }
        if (key is ECPrivateKey) {
            val spec = key.params
            val size =
                (spec.curve.field as? ECFieldFp ?: throw GeneralSecurityException("curve"))
                    .fieldSize
            val crv =
                when (size) {
                    256 -> "P-256"
                    384 -> "P-384"
                    else -> throw GeneralSecurityException("curve")
                }
            if (curve(crv).curve != spec.curve) {
                throw GeneralSecurityException("curve")
            }
            val point = multiply(spec, key.s)
            return mutableMapOf(
                "kty" to "EC",
                "crv" to crv,
                "x" to unsigned(point.affineX, size / 8),
                "y" to unsigned(point.affineY, size / 8),
            )
        }
        if (key is EdECPrivateKey) {
            val seed = key.bytes.orElseThrow { GeneralSecurityException("key") }
            val generator = KeyPairGenerator.getInstance("Ed25519")
            generator.initialize(
                NamedParameterSpec.ED25519,
                object : SecureRandom() {
                    override fun nextBytes(out: ByteArray) {
                        System.arraycopy(seed, 0, out, 0, minOf(out.size, seed.size))
                    }
                },
            )
            val pair = generator.generateKeyPair()
            val madeKey =
                pair.getPrivate() as? EdECPrivateKey ?: throw GeneralSecurityException("key")
            val made = madeKey.bytes.orElseThrow()
            if (!MessageDigest.isEqual(made, seed)) {
                throw GeneralSecurityException("cannot derive the public key")
            }
            val publicKey =
                pair.getPublic() as? EdECPublicKey ?: throw GeneralSecurityException("key")
            val point = publicKey.point
            val big = fixed(point.y, 32)
            val little = ByteArray(32)
            for (i in 0 until 32) {
                little[i] = big[31 - i]
            }
            if (point.isXOdd) {
                little[31] = (little[31].toInt() or 0x80).toByte()
            }
            return mutableMapOf("kty" to "OKP", "crv" to "Ed25519", "x" to Bytes.base64Url(little))
        }
        throw GeneralSecurityException("key type")
    }

    private fun multiply(spec: ECParameterSpec, scalar: BigInteger): ECPoint {
        val field = spec.curve.field as? ECFieldFp ?: throw GeneralSecurityException("curve")
        val p = field.p
        val a = spec.curve.a
        var result: ECPoint? = null
        for (i in scalar.bitLength() - 1 downTo 0) {
            result = add(result, result, p, a)
            if (scalar.testBit(i)) {
                result = add(result, spec.generator, p, a)
            }
        }
        return result ?: throw GeneralSecurityException("point")
    }

    private fun add(first: ECPoint?, second: ECPoint?, p: BigInteger, a: BigInteger): ECPoint? {
        if (first == null) {
            return second
        }
        if (second == null) {
            return first
        }
        val x1 = first.affineX
        val y1 = first.affineY
        val x2 = second.affineX
        val y2 = second.affineY
        val slope: BigInteger
        if (x1 == x2) {
            if (y1.add(y2).mod(p).signum() == 0) {
                return null
            }
            slope =
                x1.pow(2)
                    .multiply(BigInteger.valueOf(3))
                    .add(a)
                    .multiply(y1.shiftLeft(1).modInverse(p))
                    .mod(p)
        } else {
            slope = y2.subtract(y1).multiply(x2.subtract(x1).mod(p).modInverse(p)).mod(p)
        }
        val x = slope.pow(2).subtract(x1).subtract(x2).mod(p)
        return ECPoint(x, slope.multiply(x1.subtract(x)).subtract(y1).mod(p))
    }

    /**
     * The big-endian bytes of the value, left-padded with zeros to the length, and never shorter
     * than the value.
     */
    fun fixed(value: BigInteger, length: Int): ByteArray {
        val raw = value.toByteArray()
        val from = if (raw.size > 1 && raw[0].toInt() == 0) 1 else 0
        val size = maxOf(length, raw.size - from)
        val out = ByteArray(size)
        System.arraycopy(raw, from, out, size - (raw.size - from), raw.size - from)
        return out
    }

    private fun unsigned(value: BigInteger, length: Int): String =
        Bytes.base64Url(fixed(value, length))
}
