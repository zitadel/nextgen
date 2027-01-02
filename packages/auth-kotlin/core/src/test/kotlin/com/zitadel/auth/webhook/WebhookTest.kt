package com.zitadel.auth.webhook

import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.jose.ZitadelDecrypter
import com.zitadel.auth.jose.ZitadelJwt
import com.zitadel.auth.jose.ZitadelPemSigner
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelMemoryCache
import com.zitadel.auth.proof.ZitadelReplayGuard
import java.security.KeyPairGenerator
import java.security.spec.ECGenParameterSpec
import java.time.Duration
import java.time.Instant
import java.util.Base64
import kotlin.test.Test
import kotlin.test.assertContentEquals
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

private const val WEBHOOK =
    "{\"cases\":[{\"name\":\"valid\",\"header\":\"t=1800000000,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592" +
        "ddc938f60a615da213dedd1a3\",\"body\":\"{\\\"event\\\":\\\"user.created\\\"}\",\"valid\":true},{\"nam" +
        "e\":\"second signature matches\",\"header\":\"t=1800000000,v1=00,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa4" +
        "43ae592ddc938f60a615da213dedd1a3\",\"body\":\"{\\\"event\\\":\\\"user.created\\\"}\",\"valid\":true}" +
        ",{\"name\":\"changed body\",\"header\":\"t=1800000000,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc9" +
        "38f60a615da213dedd1a3\",\"body\":\"{\\\"event\\\":\\\"user.created\\\"} \",\"valid\":false},{\"name" +
        "\":\"old\",\"header\":\"t=1799999699,v1=579a357686e0a21dc7339e2f8b8c90a405127fda915de0b72ef6202b51ca" +
        "2aea\",\"body\":\"{\\\"event\\\":\\\"user.created\\\"}\",\"valid\":false},{\"name\":\"future\",\"hea" +
        "der\":\"t=1800000301,v1=0309d909d848bec6902b7135f2372c751e5dbecc5e3a971fc27a8f6143dbbc67\",\"body\":" +
        "\"{\\\"event\\\":\\\"user.created\\\"}\",\"valid\":false},{\"name\":\"no time\",\"header\":\"v1=ce2f" +
        "1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3\",\"body\":\"{\\\"event\\\":\\\"user.cr" +
        "eated\\\"}\",\"valid\":false},{\"name\":\"no signature\",\"header\":\"t=1800000000\",\"body\":\"{\\" +
        "\"event\\\":\\\"user.created\\\"}\",\"valid\":false},{\"name\":\"not JSON\",\"header\":\"t=180000000" +
        "0,v1=adc4ba224346f38053231b23e084113196a32df10ad1bca69b8a664b1b2aeae5\",\"body\":\"x\",\"valid\":fal" +
        "se}],\"headerName\":\"ZITADEL-Signature\",\"now\":1800000000,\"secret\":\"0123456789abcdef0123456789" +
        "abcdef\",\"toleranceSeconds\":300}"

private const val URL = "https://app.example.com/hook"

private const val HEADER = "ZITADEL-Signature"

private val KEY = ZitadelSecret.of("signing")

private class EncryptedCase(val inner: String, val body: String, val ok: Boolean)

private class ZitadelFixedClock(epochSecond: Long) : ZitadelClock {
    private var current: Instant = Instant.ofEpochSecond(epochSecond)

    override fun now(): Instant = current

    fun advance(by: Duration) {
        current = current.plus(by)
    }
}

private fun newSigner(): ZitadelPemSigner {
    val generator = KeyPairGenerator.getInstance("EC")
    generator.initialize(ECGenParameterSpec("secp256r1"))
    val encoded =
        Base64.getMimeEncoder().encodeToString(generator.generateKeyPair().getPrivate().encoded)
    return ZitadelPemSigner(
        "-----BEGIN PRIVATE KEY-----\n$encoded\n-----END PRIVATE KEY-----\n",
        "ES256",
        null,
    )
}

private fun hex(bytes: ByteArray): String = java.util.HexFormat.of().formatHex(bytes)

private fun call(key: String, body: String, at: Long): ZitadelHttpRequest {
    val mac = Bytes.hmacSha256(Bytes.utf8(key), Bytes.utf8("$at.$body"))
    return ZitadelHttpRequest.of("POST", URL)
        .withBody(body)
        .withHeader(HEADER, "t=$at,v1=00,v1=${hex(mac)}")
}

private fun refused(verifier: ZitadelWebhookVerifier, request: ZitadelHttpRequest) {
    val error =
        assertFailsWith<ZitadelAuthException>(message = request.text()) { verifier.verify(request) }
    assertEquals(ZitadelErrorCode.WEBHOOK_INVALID, error.code())
}

class WebhookTest {
    private val clock = ZitadelFixedClock(1000)

    private fun replay(): ZitadelReplayGuard = ZitadelReplayGuard(ZitadelMemoryCache(10, clock))

    private fun buildVerifier(options: ZitadelWebhookVerifier.Options): ZitadelWebhookVerifier =
        ZitadelWebhookVerifier(KEY, clock, options)

    @Test
    fun webhookVectors() {
        val file = Json.`object`(WEBHOOK)
        val verifier =
            ZitadelWebhookVerifier(
                ZitadelSecret.of(checkNotNull(Json.text(file["secret"]))),
                ZitadelFixedClock(checkNotNull(file["now"] as? Number).toLong()),
                ZitadelWebhookVerifier.Options(null, null, null, null, null, false),
            )
        val headerName = checkNotNull(Json.text(file["headerName"]))
        for (one in Json.list(file["cases"])) {
            val c = Json.map(one)
            val name = checkNotNull(Json.text(c["name"]))
            val base =
                ZitadelHttpRequest.of("POST", URL).withBody(checkNotNull(Json.text(c["body"])))
            val sent =
                if (c["header"] == null) {
                    base
                } else {
                    base.withHeader(headerName, checkNotNull(Json.text(c["header"])))
                }
            if (c["valid"] == true) {
                assertContentEquals(sent.body, verifier.verify(sent), name)
            } else {
                assertFailsWith<ZitadelAuthException>(name) { verifier.verify(sent) }
            }
        }
    }

    @Test
    fun verify() {
        val verifier = buildVerifier(ZitadelWebhookVerifier.Options(null, 20, null, replay(), null))
        assertEquals(
            "{\"a\":1}",
            String(verifier.verify(call("signing", "{\"a\":1}", 1000)), Charsets.UTF_8),
        )
        val missing = ZitadelHttpRequest.of("POST", URL).withBody("{}")
        val refusals =
            listOf(
                call("signing", "{\"a\":1}", 1000),
                call("other", "{}", 1000),
                call("signing", "{}", -2600),
                call("signing", "{\"a\":2}", 1000).withBody("{\"a\":3}"),
                missing,
                call("signing", "{\"a\":\"" + "x".repeat(30) + "\"}", 1000),
                call("signing", "nonsense", 1000),
            )
        for (request in refusals) {
            refused(verifier, request)
        }
        assertFailsWith<ZitadelAuthException> { ZitadelWebhookVerifier(null, clock) }
    }

    @Test
    fun aRepeatedCallIsRefusedWithoutAConfiguredGuard() {
        val verifier = buildVerifier(ZitadelWebhookVerifier.Options.defaults())
        verifier.verify(call("signing", "{}", 1000))
        refused(verifier, call("signing", "{}", 1000))
    }

    @Test
    fun aRepeatedCallIsAcceptedWhenTheGuardIsOff() {
        val verifier =
            buildVerifier(ZitadelWebhookVerifier.Options(null, null, null, null, null, false))
        verifier.verify(call("signing", "{}", 1000))
        assertEquals("{}", String(verifier.verify(call("signing", "{}", 1000)), Charsets.UTF_8))
    }

    @Test
    fun aChangedHeaderIsStillAReplay() {
        val verifier =
            buildVerifier(ZitadelWebhookVerifier.Options(null, null, null, replay(), null))
        verifier.verify(call("signing", "{}", 1000))
        val again = call("signing", "{}", 1000)
        val headers = LinkedHashMap(again.headers)
        val value = checkNotNull(again.header(HEADER)) + ",v1=ff"
        headers.keys.removeAll { it.equals(HEADER, ignoreCase = true) }
        headers[HEADER] = listOf(value)
        refused(verifier, ZitadelHttpRequest("POST", again.url, headers, again.body))
    }

    @Test
    fun encryptedBody() {
        val signer = newSigner()
        val inner = ZitadelJwt().sign(mapOf("user" to "ada"), signer)
        val cases =
            listOf(
                EncryptedCase(inner, "a.b.c.d.e", true),
                EncryptedCase(inner, "{\"user\":\"ada\"}", false),
                EncryptedCase(inner, "x.y.z.w.v", false),
                EncryptedCase("{\"user\":\"ada\"}", "a.b.c.d.e", false),
                EncryptedCase(inner.substring(0, inner.length - 4) + "AAAA", "a.b.c.d.e", false),
            )
        for (c in cases) {
            val opens =
                object : ZitadelDecrypter {
                    override fun decrypt(token: String): String {
                        if (token != "a.b.c.d.e") {
                            throw IllegalStateException("cannot open")
                        }
                        return c.inner
                    }
                }
            val verifier =
                buildVerifier(
                    ZitadelWebhookVerifier.Options(
                        decrypter = opens,
                        keys = { listOf(signer.publicKey) },
                    ),
                )
            val request = call("signing", c.body, 1000)
            if (c.ok) {
                assertEquals("{\"user\":\"ada\"}", String(verifier.verify(request), Charsets.UTF_8))
            } else {
                refused(verifier, request)
            }
        }
        val refusingDecrypter =
            object : ZitadelDecrypter {
                override fun decrypt(token: String): String = ""
            }
        assertFailsWith<ZitadelAuthException> {
            buildVerifier(ZitadelWebhookVerifier.Options(decrypter = refusingDecrypter))
        }
    }

    @Test
    fun aReplayAtTheLastMomentIsRefused() {
        val verifier =
            buildVerifier(ZitadelWebhookVerifier.Options(60L, null, null, replay(), null))
        verifier.verify(call("signing", "{}", 1060))
        clock.advance(Duration.ofMinutes(2))
        refused(verifier, call("signing", "{}", 1060))
    }
}
