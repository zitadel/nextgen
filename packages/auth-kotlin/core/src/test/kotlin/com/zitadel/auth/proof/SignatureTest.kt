package com.zitadel.auth.proof

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.identifier.ZitadelKeyId
import com.zitadel.auth.internal.Json
import com.zitadel.auth.jose.ZitadelClaims
import com.zitadel.auth.jose.ZitadelPemSigner
import com.zitadel.auth.jose.ZitadelPublicKey
import com.zitadel.auth.jose.ZitadelThumbprint
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttpRequest
import java.math.BigInteger
import java.net.URI
import java.security.KeyPairGenerator
import java.time.Duration
import java.time.Instant
import java.util.Base64
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

class SignatureTest {
    private companion object {
        const val HTTP_SIGNATURE =
            "{\"cases\":[{\"name\":\"get\",\"method\":\"GET\",\"url\":\"https://shop.example.com/orders?page=2\"," +
                "\"headers\":{\"Signature\":\"sig1=:QvUL3oseRBLBrYYnqAwD2APbCQGMpZp90XRZYOejBMfitrsuGhl7pgrqpa5keYHUq" +
                "ffkiFYRR9ed5BwnvlfXrg==:\",\"Signature-Input\":\"sig1=(\\\"@method\\\" \\\"@authority\\\" \\\"@path" +
                "\\\" \\\"@query\\\");created=1800000000;keyid=\\\"ec-1\\\";alg=\\\"ecdsa-p256-sha256\\\";tag=\\\"age" +
                "nt\\\"\"},\"valid\":true},{\"name\":\"post with body\",\"method\":\"POST\",\"url\":\"https://shop.ex" +
                "ample.com/orders\",\"headers\":{\"Content-Digest\":\"sha-256=:AVq9f1zFei3ZS3WQ8ErYCEJzkF7jPsXOvq5iJ2" +
                "qX+GI=:\",\"Signature\":\"sig1=:QlCCO4sLh37U2ejEXHejgH7b/FjqRj+uesJlUd06znblhryM6LAsSi0dmec3du07XA/G" +
                "o0E/EcUIt1vdXxFruw==:\",\"Signature-Input\":\"sig1=(\\\"@method\\\" \\\"@authority\\\" \\\"@path\\\"" +
                " \\\"@query\\\" \\\"content-digest\\\");created=1800000000;keyid=\\\"ec-1\\\";alg=\\\"ecdsa-p256-sha" +
                "256\\\";tag=\\\"agent\\\"\"},\"body\":\"{\\\"a\\\":1}\",\"valid\":true},{\"name\":\"other method\"," +
                "\"method\":\"DELETE\",\"url\":\"https://shop.example.com/orders?page=2\",\"headers\":{\"Signature\":" +
                "\"sig1=:QvUL3oseRBLBrYYnqAwD2APbCQGMpZp90XRZYOejBMfitrsuGhl7pgrqpa5keYHUqffkiFYRR9ed5BwnvlfXrg==:\"," +
                "\"Signature-Input\":\"sig1=(\\\"@method\\\" \\\"@authority\\\" \\\"@path\\\" \\\"@query\\\");created" +
                "=1800000000;keyid=\\\"ec-1\\\";alg=\\\"ecdsa-p256-sha256\\\";tag=\\\"agent\\\"\"},\"valid\":false},{" +
                "\"name\":\"other host\",\"method\":\"GET\",\"url\":\"https://evil.example.com/orders?page=2\",\"head" +
                "ers\":{\"Signature\":\"sig1=:QvUL3oseRBLBrYYnqAwD2APbCQGMpZp90XRZYOejBMfitrsuGhl7pgrqpa5keYHUqffkiFY" +
                "RR9ed5BwnvlfXrg==:\",\"Signature-Input\":\"sig1=(\\\"@method\\\" \\\"@authority\\\" \\\"@path\\\" \\" +
                "\"@query\\\");created=1800000000;keyid=\\\"ec-1\\\";alg=\\\"ecdsa-p256-sha256\\\";tag=\\\"agent\\\"" +
                "\"},\"valid\":false},{\"name\":\"other query\",\"method\":\"GET\",\"url\":\"https://shop.example.com" +
                "/orders?page=3\",\"headers\":{\"Signature\":\"sig1=:QvUL3oseRBLBrYYnqAwD2APbCQGMpZp90XRZYOejBMfitrsu" +
                "Ghl7pgrqpa5keYHUqffkiFYRR9ed5BwnvlfXrg==:\",\"Signature-Input\":\"sig1=(\\\"@method\\\" \\\"@authori" +
                "ty\\\" \\\"@path\\\" \\\"@query\\\");created=1800000000;keyid=\\\"ec-1\\\";alg=\\\"ecdsa-p256-sha256" +
                "\\\";tag=\\\"agent\\\"\"},\"valid\":false},{\"name\":\"changed body\",\"method\":\"POST\",\"url\":\"" +
                "https://shop.example.com/orders\",\"headers\":{\"Content-Digest\":\"sha-256=:AVq9f1zFei3ZS3WQ8ErYCEJ" +
                "zkF7jPsXOvq5iJ2qX+GI=:\",\"Signature\":\"sig1=:QlCCO4sLh37U2ejEXHejgH7b/FjqRj+uesJlUd06znblhryM6LAsS" +
                "i0dmec3du07XA/Go0E/EcUIt1vdXxFruw==:\",\"Signature-Input\":\"sig1=(\\\"@method\\\" \\\"@authority\\" +
                "\" \\\"@path\\\" \\\"@query\\\" \\\"content-digest\\\");created=1800000000;keyid=\\\"ec-1\\\";alg=\\" +
                "\"ecdsa-p256-sha256\\\";tag=\\\"agent\\\"\"},\"body\":\"{\\\"a\\\":2}\",\"valid\":false},{\"name\":" +
                "\"no signature\",\"method\":\"GET\",\"url\":\"https://shop.example.com/orders?page=2\",\"headers\":{" +
                "\"Signature-Input\":\"sig1=(\\\"@method\\\" \\\"@authority\\\" \\\"@path\\\" \\\"@query\\\");created" +
                "=1800000000;keyid=\\\"ec-1\\\";alg=\\\"ecdsa-p256-sha256\\\";tag=\\\"agent\\\"\"},\"valid\":false},{" +
                "\"name\":\"expires later\",\"method\":\"GET\",\"url\":\"https://shop.example.com/orders?page=2\",\"h" +
                "eaders\":{\"Signature\":\"sig1=:NIuier8NMAEIcB5g7lS0ybHpMP/p5mmURFTn3nbAcPhoBadAK9SURd8np1nyNJGCaywd" +
                "RBc5asJDP44BlX8oZw==:\",\"Signature-Input\":\"sig1=(\\\"@method\\\" \\\"@authority\\\" \\\"@path\\\"" +
                " \\\"@query\\\");created=1800000000;expires=1800000030;keyid=\\\"ec-2\\\";alg=\\\"ecdsa-p256-sha256" +
                "\\\";tag=\\\"agent\\\"\"},\"valid\":true},{\"name\":\"expired by its own parameter\",\"method\":\"GE" +
                "T\",\"url\":\"https://shop.example.com/orders?page=2\",\"headers\":{\"Signature\":\"sig1=:PuN6Qqhx9S" +
                "Y2z1F6HXxvhSOn99zH/MdtSN1dXRB3bIok+Xb7PLz89mS8Yu2fJKF4FNinowYS38IbjKrIcfTbkA==:\",\"Signature-Input" +
                "\":\"sig1=(\\\"@method\\\" \\\"@authority\\\" \\\"@path\\\" \\\"@query\\\");created=1800000000;expir" +
                "es=1799999970;keyid=\\\"ec-2\\\";alg=\\\"ecdsa-p256-sha256\\\";tag=\\\"agent\\\"\"},\"valid\":false}" +
                ",{\"name\":\"expires that is not a number\",\"method\":\"GET\",\"url\":\"https://shop.example.com/or" +
                "ders?page=2\",\"headers\":{\"Signature\":\"sig1=:shWqhSc0ukRtJShx7Tm5CKz7cBsGLvXrNcSvwW+/NkfscMj8rOw" +
                "5d5aZJvOyenNiC66DuHXzjZoA9wruET/SmQ==:\",\"Signature-Input\":\"sig1=(\\\"@method\\\" \\\"@authority" +
                "\\\" \\\"@path\\\" \\\"@query\\\");created=1800000000;expires=soon;keyid=\\\"ec-2\\\";alg=\\\"ecdsa-" +
                "p256-sha256\\\";tag=\\\"agent\\\"\"},\"valid\":false}],\"jwks\":{\"keys\":[{\"use\":\"sig\",\"kty\":" +
                "\"EC\",\"kid\":\"ec-1\",\"crv\":\"P-256\",\"alg\":\"ES256\",\"x\":\"DB39wf8werXn6Yahl3T5FmjUe6EJwF3y" +
                "628cx3TqfOM\",\"y\":\"sSIig7XdNunVc1l-ok3zhfTzWg5gr-Uvl4qnP-PBOzM\"},{\"use\":\"sig\",\"kty\":\"EC\"" +
                ",\"x\":\"8rHJfdSBB109vCgKUOzhMbeH2cc-SOSbe7bYav5sado\",\"y\":\"5fcybzsB2qexlD8cnNO1en6lgMYWhXswgwun5" +
                "dPOwBo\",\"crv\":\"P-256\",\"kid\":\"ec-2\",\"alg\":\"ES256\"}]},\"maxAgeSeconds\":60,\"now\":180000" +
                "0000}"

        const val ORDERS = "https://shop.example.com/orders"

        val NONE = ZitadelClaims(emptyMap())

        val ORDER_GROUP: BigInteger =
            BigInteger("FFFFFFFF00000000FFFFFFFFFFFFFFFFBCE6FAADA7179E84F3B9CAC2FC632551", 16)
    }

    private class FixedClock(epochSecond: Long) : ZitadelClock {
        private var current: Instant = Instant.ofEpochSecond(epochSecond)

        override fun now(): Instant = current

        fun advance(by: Duration) {
            current = current.plus(by)
        }
    }

    private object TestKeys {
        fun pem(): String {
            val generator = KeyPairGenerator.getInstance("EC")
            generator.initialize(java.security.spec.ECGenParameterSpec("secp256r1"))
            return "-----BEGIN PRIVATE KEY-----\n" +
                Base64.getMimeEncoder()
                    .encodeToString(generator.generateKeyPair().getPrivate().encoded) +
                "\n-----END PRIVATE KEY-----\n"
        }
    }

    private val clock = FixedClock(1000)
    private val key = ZitadelPemSigner(TestKeys.pem(), "ES256", ZitadelKeyId.of("agent"))

    private fun text(value: Any?): String = requireNotNull(Json.text(value))

    private fun httpRequest(method: String, url: String, headers: Any?): ZitadelHttpRequest {
        var request = ZitadelHttpRequest.of(method, url)
        for ((name, value) in Json.map(headers)) {
            val header = value as? String ?: continue
            request = request.withHeader(name, header)
        }
        return request
    }

    private fun checker(): ZitadelHttpSignatureChecker =
        ZitadelHttpSignatureChecker(listOf(key.publicKey), clock)

    private fun sender(): ZitadelHttpSignatureSender =
        ZitadelHttpSignatureSender(key, "agent-order", clock)

    private fun codeOf(run: () -> Unit): ZitadelErrorCode =
        assertFailsWith<ZitadelAuthException>(block = run).code()

    private fun without(request: ZitadelHttpRequest, header: String): ZitadelHttpRequest =
        ZitadelHttpRequest(
            request.method,
            request.url,
            request.headers.filterKeys { !it.equals(header, ignoreCase = true) },
            request.body,
        )

    private fun method(request: ZitadelHttpRequest, method: String): ZitadelHttpRequest =
        ZitadelHttpRequest(method, request.url, request.headers, request.body)

    private fun signed(method: String, body: String, type: String?): ZitadelHttpRequest {
        var request = ZitadelHttpRequest.of(method, ORDERS)
        if (body.isNotEmpty()) {
            request = request.withBody(body)
        }
        if (type != null) {
            request = request.withHeader("content-type", type)
        }
        return sender().prove(request, null, null)
    }

    @Test
    fun signatureCases() {
        val file = Json.`object`(HTTP_SIGNATURE)
        val keys =
            Json.list(Json.map(file["jwks"])["keys"])
                .map { Json.map(it) }
                .map { k ->
                    ZitadelPublicKey(
                        k,
                        Json.text(k["alg"]),
                        Json.text(k["kid"])?.let { ZitadelKeyId.of(it) },
                    )
                }
        val now = requireNotNull(file["now"] as? Number).toLong()
        for (one in Json.list(file["cases"])) {
            val c = Json.map(one)
            val checker = ZitadelHttpSignatureChecker(keys, FixedClock(now))
            var request = httpRequest(text(c["method"]), text(c["url"]), c["headers"])
            val body = Json.text(c["body"])
            if (body != null) {
                request = request.withBody(body)
            }
            val sent = request
            val claims = ZitadelClaims(emptyMap())
            if (c["valid"] == true) {
                checker.check(sent, claims)
            } else {
                assertFailsWith<ZitadelAuthException>(text(c["name"])) {
                    checker.check(sent, claims)
                }
            }
        }
    }

    @Test
    fun signature() {
        val checker = checker()
        val good =
            sender()
                .prove(
                    ZitadelHttpRequest.of("POST", "$ORDERS?a=1").withBody("{\"n\":1}"),
                    ZitadelAccessToken.of("at"),
                    null,
                )
        checker.check(good, NONE)
        assertEquals("{\"n\":1}", good.text())
        assertEquals(ZitadelErrorCode.PROOF_REPEATED, codeOf { checker.check(good, NONE) })
        clock.advance(Duration.ofSeconds(1))
        val next =
            sender()
                .prove(
                    ZitadelHttpRequest.of("POST", "$ORDERS?a=1").withBody("{\"n\":1}"),
                    ZitadelAccessToken.of("at"),
                    null,
                )
        val changes =
            listOf(
                method(next, "PUT"),
                next.withUrl(URI.create("https://evil.example.com/orders?a=1")),
                next.withUrl(URI.create("$ORDERS?a=2")),
                next.withHeader("authorization", "Bearer other"),
                next.withBody("{\"n\":2}"),
                without(next, "content-digest"),
            )
        for (changed in changes) {
            assertEquals(ZitadelErrorCode.PROOF_INVALID, codeOf { checker.check(changed, NONE) })
        }
        val late =
            sender()
                .prove(
                    ZitadelHttpRequest.of("POST", "$ORDERS?a=1").withBody("{\"n\":1}"),
                    ZitadelAccessToken.of("at"),
                    null,
                )
        clock.advance(Duration.ofMinutes(2))
        assertEquals(ZitadelErrorCode.PROOF_INVALID, codeOf { checker.check(late, NONE) })
        assertEquals(
            ZitadelErrorCode.PROOF_INVALID,
            codeOf { checker.check(ZitadelHttpRequest.get("https://shop.example.com/"), NONE) },
        )
        val ported =
            sender()
                .prove(ZitadelHttpRequest.get("https://shop.example.com:443/orders"), null, null)
        checker.check(ported.withUrl(URI.create(ORDERS)), NONE)
    }

    @Test
    fun aSecondFormOfTheSignatureIsStillAReplay() {
        val checker = checker()
        val out = sender().prove(ZitadelHttpRequest.get(ORDERS), ZitadelAccessToken.of("at"), null)
        checker.check(out, NONE)
        val header = requireNotNull(out.header("signature"))
        val raw =
            Base64.getDecoder().decode(header.substring(header.indexOf(':') + 1, header.length - 1))
        val other = ORDER_GROUP.subtract(BigInteger(1, raw.copyOfRange(32, 64))).toByteArray()
        raw.fill(0.toByte(), 32, 64)
        val length = minOf(other.size, 32)
        other.copyInto(
            raw,
            destinationOffset = 64 - length,
            startIndex = other.size - length,
            endIndex = other.size,
        )
        val again =
            out.withHeader("signature", "sig1=:" + Base64.getEncoder().encodeToString(raw) + ":")
        assertEquals(ZitadelErrorCode.PROOF_REPEATED, codeOf { checker.check(again, NONE) })
    }

    @Test
    fun replayProtectionIsOnByDefault() {
        val checker = ZitadelHttpSignatureChecker(listOf(key.publicKey))
        val sender = ZitadelHttpSignatureSender(key)
        val first = sender.prove(ZitadelHttpRequest.get(ORDERS), null, null)
        checker.check(first, NONE)
        assertEquals(ZitadelErrorCode.PROOF_REPEATED, codeOf { checker.check(first, NONE) })
        checker.check(sender.prove(ZitadelHttpRequest.get(ORDERS), null, null), NONE)
    }

    @Test
    fun aBoundTokenNeedsTheKeyOfTheSignature() {
        val checker = checker()
        val own = ZitadelThumbprint.of(key.publicKey)
        val cases =
            listOf<Pair<Map<String, String>, Boolean>>(
                mapOf("jkt" to own) to true,
                mapOf("jkt" to "other") to false,
                mapOf("x5t#S256" to "abc") to false,
                emptyMap<String, String>() to false,
            )
        for ((binding, ok) in cases) {
            val claims = ZitadelClaims(mapOf("cnf" to binding))
            val out = sender().prove(ZitadelHttpRequest.get(ORDERS), null, null)
            if (ok) {
                checker.check(out, claims)
            } else {
                assertFailsWith<ZitadelAuthException> { checker.check(out, claims) }
            }
        }
    }

    @Test
    fun aReplayAtTheLastMomentIsRefused() {
        val ahead = ZitadelHttpSignatureSender(key, null, FixedClock(1060))
        val checker = checker()
        val signed = ahead.prove(ZitadelHttpRequest.get(ORDERS), null, null)
        checker.check(signed, NONE)
        clock.advance(Duration.ofMinutes(2))
        assertEquals(ZitadelErrorCode.PROOF_REPEATED, codeOf { checker.check(signed, NONE) })
    }

    @Test
    fun anEmptyBodyHasADigest() {
        val checker = checker()
        for (verb in listOf("POST", "PUT", "PATCH")) {
            val request = signed(verb, "", null)
            assertNotNull(request.header("content-digest"), verb)
            assertTrue(
                request.header("signature-input")?.contains("\"content-digest\"") == true,
                verb,
            )
            checker.check(request, NONE)
        }
        val added = signed("GET", "", null).withHeader("content-digest", "sha-256=:AAAA:")
        val taken = signed("DELETE", "{\"a\":1}", null).withBody(ByteArray(0))
        val bare = method(signed("GET", "", null), "POST")
        val refused =
            listOf(
                added,
                taken,
                bare,
                signed("POST", "--x--", "multipart/form-data; boundary=x"),
                signed("POST", "--x--", " Multipart/Mixed; boundary=x"),
            )
        for (request in refused) {
            assertFailsWith<ZitadelAuthException> { checker.check(request, NONE) }
        }
    }
}
