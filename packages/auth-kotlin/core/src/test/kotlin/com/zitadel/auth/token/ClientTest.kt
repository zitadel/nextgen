package com.zitadel.auth.token

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.jose.ZitadelJwt
import com.zitadel.auth.jose.ZitadelPemSigner
import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.proof.ZitadelDPoPSender
import java.security.KeyPairGenerator
import java.security.spec.ECGenParameterSpec
import java.time.Duration
import java.util.Base64
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

private fun signer(): ZitadelPemSigner {
    val generator = KeyPairGenerator.getInstance("EC")
    generator.initialize(ECGenParameterSpec("secp256r1"))
    val encoded = generator.generateKeyPair().private.encoded
    val pem =
        "-----BEGIN PRIVATE KEY-----\n" +
            Base64.getMimeEncoder().encodeToString(encoded) +
            "\n-----END PRIVATE KEY-----\n"
    return ZitadelPemSigner(pem, "ES256", null)
}

class ClientTest {
    private val timeout = Duration.ofSeconds(1)
    private val source = ZitadelTokenSource { ZitadelAccessToken.of("at") }
    private val echo = ZitadelHttp { request, _ ->
        ZitadelHttpResponse.of(200, request.header("authorization").toString())
    }

    @Test
    fun clientSendsTheTokenToOneOriginOnly() {
        val client = ZitadelAuthorizedClient(source, echo)
        assertEquals(
            "Bearer at",
            client.send(ZitadelHttpRequest.get("https://api.example.com/"), timeout).text(),
        )
        assertEquals(
            "null",
            client.send(ZitadelHttpRequest.get("https://other.example.com/"), timeout).text(),
        )
        val fresh = ZitadelAuthorizedClient(source, echo)
        assertFailsWith<ZitadelAuthException> {
            fresh.send(ZitadelHttpRequest.get("http://api.example.com"), timeout)
        }
    }

    @Test
    fun clientSendsAProofAndTheNonce() {
        val seen = ArrayList<String?>()
        val api = ZitadelHttp { request, _ ->
            val proof = ZitadelJwt.peek(requireNotNull(request.header("dpop")))
            if ("DPoP at" != request.header("authorization") || proof.text("ath") == null) {
                ZitadelHttpResponse.of(418)
            } else {
                seen.add(proof.text("jti"))
                if ("n-1" != proof.text("nonce") || request.url.path == "/always") {
                    ZitadelHttpResponse.of(401)
                        .withHeader("dpop-nonce", "n-1")
                        .withHeader(
                            "www-authenticate",
                            "DPoP error=\"use_dpop_nonce\", algs=\"ES256\"",
                        )
                } else {
                    ZitadelHttpResponse.of(200, request.text())
                }
            }
        }
        val client = ZitadelAuthorizedClient(source, api, ZitadelDPoPSender(signer()), listOf())
        val request = ZitadelHttpRequest.of("POST", "https://api.example.com/").withBody("order")
        val first = client.send(request, timeout)
        assertEquals(200, first.status)
        assertEquals("order", first.text())
        assertEquals(2, seen.size)
        assertEquals(200, client.send(request, timeout).status)
        assertEquals(3, seen.size)
        val always =
            client.send(
                ZitadelHttpRequest.of("POST", "https://api.example.com/always").withBody("o"),
                timeout,
            )
        assertEquals(401, always.status)
        assertEquals(5, seen.size, "retried once")
        assertEquals(seen.size, seen.toSet().size, "a proof was used twice")
    }

    @Test
    fun aProofNeverGoesToAnotherOrigin() {
        val client =
            ZitadelAuthorizedClient(
                source,
                ZitadelHttp { request, _ ->
                    ZitadelHttpResponse.of(
                        200,
                        request.header("authorization").toString() +
                            request.header("dpop").toString(),
                    )
                },
                ZitadelDPoPSender(signer()),
                listOf("https://api.example.com"),
            )
        assertEquals(
            "nullnull",
            client.send(ZitadelHttpRequest.get("https://other.example.com/"), timeout).text(),
        )
    }
}
