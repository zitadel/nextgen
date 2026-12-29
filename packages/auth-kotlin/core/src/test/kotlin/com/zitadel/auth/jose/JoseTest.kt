package com.zitadel.auth.jose

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.identifier.ZitadelKeyId
import com.zitadel.auth.internal.Json
import java.security.KeyPair
import java.security.KeyPairGenerator
import java.security.interfaces.ECPrivateKey
import java.security.spec.ECGenParameterSpec
import java.util.Base64
import java.util.HexFormat
import java.util.concurrent.atomic.AtomicBoolean
import java.util.zip.Deflater
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull
import kotlin.test.assertTrue

private val RSA: KeyPair = TestKeys.rsa(2048)

private val EC: KeyPair = TestKeys.ec("secp256r1")

private val WEAK: String = TestKeys.pem(TestKeys.rsa(1024))

private class Vector(
    val name: String,
    val curve: Boolean,
    val token: String,
    val plaintext: String?,
)

private fun codeOf(run: () -> Unit): ZitadelErrorCode =
    assertFailsWith<ZitadelAuthException>(block = run).code()

private fun text(map: Map<String, Any?>, name: String): String = checkNotNull(Json.text(map[name]))

private fun keys(jwks: Any?): List<ZitadelPublicKey> =
    Json.list(Json.map(jwks)["keys"]).map { item ->
        val key = Json.map(item)
        ZitadelPublicKey(
            key,
            Json.text(key["alg"]),
            Json.text(key["kid"])?.let { ZitadelKeyId.of(it) },
        )
    }

private fun pemOf(algorithm: String, parameter: Any?): String {
    val generator = KeyPairGenerator.getInstance(algorithm)
    when (parameter) {
        is Int -> generator.initialize(parameter)
        is String -> generator.initialize(ECGenParameterSpec(parameter))
    }
    val encoded = generator.generateKeyPair().getPrivate().encoded
    return "-----BEGIN PRIVATE KEY-----\n" +
        Base64.getMimeEncoder().encodeToString(encoded) +
        "\n-----END PRIVATE KEY-----\n"
}

private fun es256(): ZitadelPemSigner =
    ZitadelPemSigner(pemOf("EC", "secp256r1"), "ES256", ZitadelKeyId.of("k1"))

private fun privateMember(): Map<String, Any?> {
    val pair = TestKeys.ec("secp256r1")
    val jwk = TestKeys.ecJwk(pair.getPublic())
    jwk["d"] = TestKeys.number(checkNotNull(pair.getPrivate() as? ECPrivateKey).s, 32)
    val token =
        TestKeys.sign(
            pair.getPrivate(),
            "SHA256withECDSAinP1363Format",
            "{\"alg\":\"ES256\",\"kid\":\"refused\",\"typ\":\"at+jwt\"}",
            "{\"aud\":[\"https://api.example.com\"],\"client_id\":\"app\",\"exp\":1800003600," +
                "\"iat\":1800000000,\"iss\":\"https://zitadel.example.com\",\"jti\":\"j1\",\"sub\":\"ada\"}",
        )
    return mapOf("name" to "private member", "jwk" to jwk, "token" to token)
}

private fun oaep(header: String): Jwe = Jwe.of("RSA-OAEP-256", "A256GCM", RSA.getPublic(), header)

private fun header(algorithm: String, encryption: String): String =
    "{\"alg\":\"" + algorithm + "\",\"enc\":\"" + encryption + "\"}"

private fun epk(pair: KeyPair): String = Json.write(TestKeys.ecJwk(pair.getPublic()))

private fun agreement(algorithm: String, encryption: String, members: (KeyPair) -> String): Jwe =
    Jwe.of(algorithm, encryption, EC.getPublic(), "").header { ephemeral ->
        "{\"alg\":\"" +
            algorithm +
            "\",\"enc\":\"" +
            encryption +
            "\"" +
            members(checkNotNull(ephemeral)) +
            "}"
    }

private fun wrapping(members: (KeyPair) -> String): Jwe =
    agreement("ECDH-ES+A256KW", "A256GCM", members)

private fun changedKey(change: (MutableMap<String, Any?>) -> Unit): Jwe = wrapping { ephemeral ->
    val jwk = TestKeys.ecJwk(ephemeral.getPublic())
    change(jwk)
    ",\"epk\":" + Json.write(jwk)
}

private fun flipped(token: String, part: Int): String {
    val parts = token.split(".").toMutableList()
    val bytes = Base64.getUrlDecoder().decode(parts[part])
    bytes[bytes.size - 1] = (bytes[bytes.size - 1].toInt() xor 1).toByte()
    parts[part] = TestKeys.base64(bytes)
    return parts.joinToString(".")
}

private fun unusedBits(token: String): String {
    val alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
    val last = token[token.length - 1]
    return token.substring(0, token.length - 1) + alphabet[alphabet.indexOf(last) + 1]
}

private fun deflated(text: String): ByteArray {
    val deflater = Deflater(Deflater.DEFAULT_COMPRESSION, true)
    deflater.setInput(text.toByteArray(Charsets.UTF_8))
    deflater.finish()
    val out = ByteArray(64)
    val length = deflater.deflate(out)
    deflater.end()
    return out.copyOf(length)
}

private fun vectors(): List<Vector> {
    val plain = header("RSA-OAEP-256", "A256GCM")
    val open = oaep(plain).seal()
    val key: (KeyPair) -> String = { ephemeral -> ",\"epk\":" + epk(ephemeral) }
    val broken = oaep(plain).seal().split(".").toMutableList()
    broken[3] = broken[3].substring(0, 2) + "\n" + broken[3].substring(2)
    val four = oaep(plain).seal()
    return listOf(
        Vector("RSA-OAEP-256 with A256GCM", false, open, "hello"),
        Vector(
            "RSA-OAEP-256 with A128CBC-HS256",
            false,
            Jwe.of(
                    "RSA-OAEP-256",
                    "A128CBC-HS256",
                    RSA.getPublic(),
                    header("RSA-OAEP-256", "A128CBC-HS256"),
                )
                .seal(),
            null,
        ),
        Vector("changed", false, flipped(open, 4), null),
        Vector(
            "RSA1_5",
            false,
            Jwe.of("RSA1_5", "A256GCM", RSA.getPublic(), header("RSA1_5", "A256GCM")).seal(),
            null,
        ),
        Vector("not encrypted", false, "a.b.c", null),
        Vector("ECDH-ES+A256KW with A256GCM", true, wrapping(key).seal(), "hello"),
        Vector("ECDH-ES without key wrap", true, agreement("ECDH-ES", "A256GCM", key).seal(), null),
        Vector(
            "ECDH-ES+A256KW with A128GCM",
            true,
            agreement("ECDH-ES+A256KW", "A128GCM", key).seal(),
            null,
        ),
        Vector(
            "apu and apv",
            true,
            wrapping { ephemeral ->
                    key(ephemeral) +
                        ",\"apu\":\"" +
                        TestKeys.base64("sender") +
                        "\",\"apv\":\"" +
                        TestKeys.base64("receiver") +
                        "\""
                }
                .parties("sender", "receiver")
                .seal(),
            "hello",
        ),
        Vector(
            "white space around the token",
            false,
            "\n " + oaep(plain).seal() + " \r\n",
            "hello",
        ),
        Vector(
            "crit that is null",
            false,
            oaep("{\"alg\":\"RSA-OAEP-256\",\"enc\":\"A256GCM\",\"crit\":null}").seal(),
            null,
        ),
        Vector(
            "crit that names a header",
            false,
            oaep("{\"alg\":\"RSA-OAEP-256\",\"enc\":\"A256GCM\",\"crit\":[\"x\"],\"x\":1}").seal(),
            null,
        ),
        Vector(
            "zip",
            false,
            oaep("{\"alg\":\"RSA-OAEP-256\",\"enc\":\"A256GCM\",\"zip\":\"DEF\"}")
                .plaintext(deflated("hello"))
                .seal(),
            null,
        ),
        Vector(
            "zip that is null",
            false,
            oaep("{\"alg\":\"RSA-OAEP-256\",\"enc\":\"A256GCM\",\"zip\":null}").seal(),
            null,
        ),
        Vector("tag of 12 bytes", false, oaep(plain).sizes(32, 12, 12).seal(), null),
        Vector("initial value of 16 bytes", false, oaep(plain).sizes(32, 16, 16).seal(), null),
        Vector("content key of 16 bytes", false, oaep(plain).sizes(16, 12, 16).seal(), null),
        Vector("alg in lower case", false, oaep(header("rsa-oaep-256", "A256GCM")).seal(), null),
        Vector(
            "enc in upper case",
            false,
            oaep("{\"alg\":\"RSA-OAEP-256\",\"ENC\":\"A256GCM\"}").seal(),
            null,
        ),
        Vector("four parts", false, four.substring(0, four.lastIndexOf('.')), null),
        Vector("six parts", false, oaep(plain).seal() + ".AAAA", null),
        Vector("header that is a list", false, oaep("[]").seal(), null),
        Vector("padding", false, oaep(plain).seal() + "==", null),
        Vector("line break in a part", false, broken.joinToString("."), null),
        Vector("unused bits set", false, unusedBits(oaep(plain).seal()), null),
        Vector("RSA algorithm for an EC key", true, oaep(plain).seal(), null),
        Vector("EC algorithm for an RSA key", false, wrapping(key).seal(), null),
        Vector("epk that is missing", true, wrapping { "" }.seal(), null),
        Vector(
            "epk of another key type",
            true,
            changedKey { jwk -> jwk["kty"] = "RSA" }.seal(),
            null,
        ),
        Vector(
            "epk that names another curve",
            true,
            changedKey { jwk -> jwk["crv"] = "P-384" }.seal(),
            null,
        ),
        Vector(
            "epk on P-384",
            true,
            wrapping {
                ",\"epk\":" + Json.write(TestKeys.ecJwk(TestKeys.ec("secp384r1").getPublic()))
            }
                .seal(),
            null,
        ),
        Vector(
            "epk with a private member",
            true,
            wrapping { ephemeral ->
                val jwk = TestKeys.ecJwk(ephemeral.getPublic())
                jwk["d"] =
                    TestKeys.number(checkNotNull(ephemeral.getPrivate() as? ECPrivateKey).s, 32)
                ",\"epk\":" + Json.write(jwk)
            }
                .seal(),
            null,
        ),
        Vector(
            "epk with a coordinate that is a list",
            true,
            changedKey { jwk -> jwk["x"] = listOf(jwk["x"]) }.seal(),
            null,
        ),
        Vector(
            "epk that is not on the curve",
            true,
            changedKey { jwk -> jwk["y"] = "AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE" }.seal(),
            null,
        ),
        Vector("wrapped key changed", true, flipped(wrapping(key).seal(), 1), null),
        Vector(
            "apu that is a number",
            true,
            wrapping { ephemeral -> key(ephemeral) + ",\"apu\":1" }.seal(),
            null,
        ),
        Vector(
            "apu that is not base64url",
            true,
            wrapping { ephemeral -> key(ephemeral) + ",\"apu\":\"!\"" }.seal(),
            null,
        ),
    )
}

class JoseTest {
    @Test
    fun refusedKeys() {
        val file = Json.`object`(JoseVectors.JWT)
        val jwt = ZitadelJwt(ZitadelFixedClock(checkNotNull(file["now"] as? Number).toLong()))
        val expected = ZitadelJwtExpectation.of(Json.text(file["issuer"]), text(file, "audience"))
        for (one in Json.list(file["refusedKeys"])) {
            val listed = Json.map(one)
            val vector = if ("private member" == listed["name"]) privateMember() else listed
            val key = keys(mapOf("keys" to listOf(vector["jwk"])))
            assertFailsWith<ZitadelAuthException>(text(vector, "name")) {
                jwt.verify(text(vector, "token"), { _ -> key }, expected)
            }
        }
    }

    @Test
    fun jWECases() {
        val rsa = TestKeys.pem(RSA)
        val ec = TestKeys.pem(EC)
        for (c in vectors()) {
            val decrypter =
                ZitadelPemDecrypter(
                    if (c.curve) ec else rsa,
                    if (c.curve) "ECDH-ES+A256KW" else "RSA-OAEP-256",
                )
            val plaintext = c.plaintext
            if (plaintext == null) {
                assertFailsWith<ZitadelAuthException>(c.name) { decrypter.decrypt(c.token) }
            } else {
                assertEquals(plaintext, decrypter.decrypt(c.token), c.name)
            }
        }
        assertFailsWith<ZitadelAuthException> { ZitadelPemDecrypter(WEAK) }
    }

    @Test
    fun thumbprintCases() {
        for (one in Json.list(Json.parse(JoseVectors.THUMBPRINT_CASES))) {
            val case = Json.map(one)
            val jwk = Json.map(case["jwk"])
            assertEquals(
                case["thumbprint"],
                ZitadelThumbprint.of(ZitadelPublicKey(jwk, Json.text(jwk["alg"]), null)),
            )
        }
    }

    @Test
    fun signAndVerifyEveryAlgorithm() {
        val rsa = pemOf("RSA", 2048)
        val keys =
            mapOf(
                "RS256" to rsa,
                "PS256" to rsa,
                "ES256" to pemOf("EC", "secp256r1"),
                "ES384" to pemOf("EC", "secp384r1"),
                "EdDSA" to pemOf("Ed25519", null),
            )
        val jwt = ZitadelJwt()
        val any = ZitadelJwtExpectation.any().expiryOptional()
        for ((algorithm, pem) in keys) {
            val signer = ZitadelPemSigner(pem, algorithm, ZitadelKeyId.of("k1"))
            val token = jwt.sign(mapOf("sub" to "ada"), signer)
            assertEquals(
                "ada",
                jwt.verify(token, { _ -> listOf(signer.publicKey) }, any).text("sub"),
                algorithm,
            )
            val other = es256().publicKey
            assertEquals(
                ZitadelErrorCode.TOKEN_INVALID,
                codeOf { jwt.verify(token, { _ -> listOf(other) }, any) },
                algorithm,
            )
        }
    }

    @Test
    fun verifyRefusesNoneAndCritical() {
        val signer = es256()
        val jwt = ZitadelJwt()
        val any = ZitadelJwtExpectation.any().expiryOptional()
        val encoder = Base64.getUrlEncoder().withoutPadding()
        val none =
            encoder.encodeToString("{\"alg\":\"none\"}".toByteArray()) +
                "." +
                encoder.encodeToString("{}".toByteArray()) +
                "."
        assertFailsWith<ZitadelAuthException> {
            jwt.verify(none, { _ -> listOf(signer.publicKey) }, any)
        }
        val critical = jwt.sign(emptyMap(), signer, mapOf("crit" to listOf("x")))
        assertFailsWith<ZitadelAuthException> {
            jwt.verify(critical, { _ -> listOf(signer.publicKey) }, any)
        }
    }

    @Test
    fun refusesACustomAlgorithmNamedNoneOrHs() {
        for (algorithmName in listOf("none", "HS256")) {
            val custom =
                object : ZitadelAlgorithm {
                    override val name: String = algorithmName

                    override fun verify(
                        key: ZitadelPublicKey,
                        data: ByteArray,
                        signature: ByteArray,
                    ): Boolean = true
                }
            assertEquals(
                ZitadelErrorCode.CONFIG_INVALID,
                codeOf { ZitadelJwt(listOf(custom), ZitadelFixedClock(1000), 60L) },
                algorithmName,
            )
        }
    }

    @Test
    fun refusesWhatIsNotAPrivateKey() {
        val sec1 = pemOf("EC", "secp256r1").replace("PRIVATE KEY", "EC PRIVATE KEY")
        assertEquals(
            ZitadelErrorCode.CONFIG_INVALID,
            codeOf { ZitadelPemSigner(sec1, "ES256", null) },
        )
        assertEquals(
            ZitadelErrorCode.CONFIG_INVALID,
            codeOf { ZitadelPemDecrypter(sec1, "ECDH-ES+A256KW") },
        )
    }

    @Test
    fun refusesAKeyOfAnotherCurveOfTheSameSize() {
        for (curve in listOf("06052b8104000a", "06092b2403030208010107")) {
            val pem = onCurve(curve)
            assertEquals(
                ZitadelErrorCode.CONFIG_INVALID,
                codeOf { ZitadelPemSigner(pem, "ES256", null) },
                curve,
            )
            assertEquals(
                ZitadelErrorCode.CONFIG_INVALID,
                codeOf { ZitadelPemDecrypter(pem, "ECDH-ES+A256KW") },
                curve,
            )
        }
    }

    private fun onCurve(curve: String): String {
        val hex = HexFormat.of()
        val p256 = "06082a8648ce3d030107"
        val generated = pemOf("EC", "secp256r1").replace(Regex("-----[^-]+-----|\\s"), "")
        val key = hex.formatHex(Base64.getDecoder().decode(generated))
        val algorithm = "06072a8648ce3d0201" + curve
        val body =
            "020100" +
                "30" +
                hex.toHexDigits((algorithm.length / 2).toByte()) +
                algorithm +
                key.substring(key.indexOf(p256) + p256.length)
        val length = hex.toHexDigits((body.length / 2).toByte())
        val der = hex.parseHex("30" + (if (body.length / 2 < 128) length else "81$length") + body)
        return "-----BEGIN PRIVATE KEY-----\n" +
            Base64.getMimeEncoder().encodeToString(der) +
            "\n-----END PRIVATE KEY-----\n"
    }

    @Test
    fun removesWhiteSpaceWithoutBacktracking() {
        val decrypter = ZitadelPemDecrypter(TestKeys.pem(RSA))
        val token = "a" + " ".repeat(500_000) + "a"
        val finished = AtomicBoolean(false)
        val worker = Thread {
            assertFailsWith<ZitadelAuthException> { decrypter.decrypt(token) }
            finished.set(true)
        }
        worker.start()
        worker.join(30_000)
        assertTrue(finished.get())
    }

    @Test
    fun parseRefusesBadTokens() {
        for (token in listOf("", "a.b", "a.b.c", "e30.bnVsbA.x")) {
            assertEquals(
                ZitadelErrorCode.TOKEN_INVALID,
                codeOf {
                    ZitadelJwt().verify(token, { _ -> emptyList() }, ZitadelJwtExpectation.any())
                },
                token,
            )
        }
    }

    @Test
    fun checkTime() {
        val signer = es256()
        val jwt = ZitadelJwt(ZitadelFixedClock(1000))
        val verifyClaims = { claims: Map<String, Any?> ->
            jwt.verify(
                jwt.sign(claims, signer),
                { _ -> listOf(signer.publicKey) },
                ZitadelJwtExpectation.of(null),
            )
        }
        val want = ZitadelJwtExpectation.of(null)
        assertTrue(want.requireExpiry)
        verifyClaims(mapOf("exp" to 1100))
        verifyClaims(mapOf("exp" to 990))
        assertEquals(ZitadelErrorCode.TOKEN_EXPIRED, codeOf { verifyClaims(mapOf("exp" to 900)) })
        val refused =
            listOf<Map<String, Any?>>(
                emptyMap(),
                mapOf("exp" to 2000, "nbf" to 1500),
                mapOf("exp" to 2000, "iat" to 1500),
            )
        for (claims in refused) {
            assertEquals(
                ZitadelErrorCode.TOKEN_INVALID,
                codeOf { verifyClaims(claims) },
                claims.toString(),
            )
        }
    }

    @Test
    fun claims() {
        val claims = ZitadelClaims(mapOf("aud" to listOf("a", "b"), "sub" to "x", "one" to "y"))
        assertEquals(2, claims.texts("aud").size)
        assertEquals("x", claims.text("sub"))
        assertEquals(listOf("y"), claims.texts("one"))
        assertTrue(claims.texts("none").isEmpty())
        assertNull(claims.text("aud"))
    }

    @Test
    fun signerRefusesWrongAlgorithm() {
        assertEquals(
            ZitadelErrorCode.CONFIG_INVALID,
            codeOf { ZitadelPemSigner(pemOf("EC", "secp256r1"), "RS256", null) },
        )
    }

    @Test
    fun keyFileSigner() {
        val file =
            Json.write(
                mapOf(
                    "type" to "serviceaccount",
                    "keyId" to "7",
                    "userId" to "42",
                    "key" to pemOf("RSA", 2048),
                ),
            )
        val signer = ZitadelKeyFileSigner.of(file)
        assertEquals("42", signer.subject)
        assertEquals("7", signer.publicKey.keyId?.value)
        for (bad in listOf("{", "{}", "{\"keyId\":\"1\",\"userId\":\"2\",\"key\":\"x\"}")) {
            assertEquals(
                ZitadelErrorCode.CONFIG_INVALID,
                codeOf { ZitadelKeyFileSigner.of(bad) },
                bad,
            )
        }
    }

    @Test
    fun pEMDecrypter() {
        for (key in listOf(WEAK, pemOf("Ed25519", null), pemOf("EC", "secp384r1"), "x")) {
            assertEquals(
                ZitadelErrorCode.CONFIG_INVALID,
                codeOf { ZitadelPemDecrypter(key, "ECDH-ES+A256KW") },
            )
        }
        val decrypter = ZitadelPemDecrypter(pemOf("EC", "secp256r1"), "ECDH-ES+A256KW")
        assertEquals(ZitadelErrorCode.TOKEN_INVALID, codeOf { decrypter.decrypt("junk") })
    }

    @Test
    fun thumbprintRFC7638Vector() {
        val n =
            "0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebW" +
                "KRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQM" +
                "icAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcR" +
                "wr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw"
        assertEquals(
            "NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs",
            ZitadelThumbprint.of(
                ZitadelPublicKey(mapOf("kty" to "RSA", "n" to n, "e" to "AQAB"), "RS256", null),
            ),
        )
    }
}
