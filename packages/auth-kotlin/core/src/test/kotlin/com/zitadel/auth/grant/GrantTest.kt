package com.zitadel.auth.grant

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.credential.ZitadelPublicCredential
import com.zitadel.auth.credential.ZitadelRefreshToken
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.credential.ZitadelSignedCredential
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.identifier.ZitadelClientId
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Params
import com.zitadel.auth.jose.ZitadelJwt
import com.zitadel.auth.jose.ZitadelPemSigner
import com.zitadel.auth.metadata.ZitadelServerMetadata
import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.port.ZitadelServices
import com.zitadel.auth.proof.ZitadelDPoPSender
import java.net.URLDecoder
import java.nio.charset.StandardCharsets
import java.security.KeyPairGenerator
import java.security.spec.ECGenParameterSpec
import java.util.Base64
import java.util.UUID
import java.util.concurrent.atomic.AtomicInteger
import java.util.stream.IntStream
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNotEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull

private const val ID = "https://id.example.com"

private const val REFRESH_CASES =
    "[{\"name\":\"renewed\",\"status\":200,\"body\":{\"access_token\":\"new\",\"token_type\":\"Bearer\"," +
        "\"expires_in\":3600,\"refresh_token\":\"r2\"},\"error\":null},{\"name\":\"invalid grant\",\"status\"" +
        ":400,\"body\":{\"error\":\"invalid_grant\"},\"error\":\"renewal_refused\"},{\"name\":\"invalid reque" +
        "st\",\"status\":400,\"body\":{\"error\":\"invalid_request\"},\"error\":\"renewal_refused\"},{\"name" +
        "\":\"invalid client\",\"status\":401,\"body\":{\"error\":\"invalid_client\"},\"error\":\"server_refu" +
        "sed\"},{\"name\":\"server error\",\"status\":500,\"body\":{},\"error\":\"server_unavailable\"},{\"na" +
        "me\":\"too many requests\",\"status\":429,\"body\":{},\"error\":\"server_unavailable\"}]"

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

private fun form(request: ZitadelHttpRequest): Map<String, String> {
    val out = LinkedHashMap<String, String>()
    for (pair in request.text().split("&")) {
        val parts = pair.split("=", limit = 2)
        out[URLDecoder.decode(parts[0], StandardCharsets.UTF_8)] =
            URLDecoder.decode(if (parts.size > 1) parts[1] else "", StandardCharsets.UTF_8)
    }
    return out
}

private fun json(status: Int, body: String): ZitadelHttpResponse =
    ZitadelHttpResponse.json(status, body)

private fun client(http: ZitadelHttp, algorithms: List<String>?): ZitadelTokenClient {
    val metadata =
        ZitadelServerMetadata(
            ID,
            null,
            "$ID/token",
            null,
            "$ID/introspect",
            "$ID/revoke",
            null,
            null,
            false,
            false,
            algorithms,
        )
    return ZitadelTokenClient(
        { metadata },
        ZitadelPublicCredential(ZitadelClientId.of("app")),
        ZitadelServices.builder().http(http).build(),
        ZitadelClientId.of("app"),
    )
}

private fun renewer(http: ZitadelHttp): ZitadelTokenRenewer {
    val client = client(http, null)
    return ZitadelTokenRenewer(
        client,
        ZitadelSealer(listOf(ZitadelSecret.of("s".repeat(32)))),
        client.services,
    )
}

private fun held(refresh: String): ZitadelTokenSet =
    ZitadelTokenSet(
        ZitadelAccessToken.of("old"),
        null,
        ZitadelRefreshToken.of(refresh),
        null,
        emptyList(),
    )

private fun code(run: () -> Any?): ZitadelErrorCode =
    assertFailsWith<ZitadelAuthException> { run() }.code()

private fun dpop(algorithms: List<String>?, http: ZitadelHttp): ZitadelTokenClient =
    client(http, algorithms).withDpop(ZitadelDPoPSender(signer()))

private fun answer(token: String, type: String): String =
    "{\"access_token\":\"$token\",\"token_type\":\"$type\"}"

private fun signedDpop(
    calls: MutableList<ZitadelHttpRequest>,
    algorithms: List<String>?,
    respond: (ZitadelHttpRequest) -> ZitadelHttpResponse,
): ZitadelTokenClient =
    dpop(
            algorithms,
            ZitadelHttp { request, _ ->
                calls.add(request)
                respond(request)
            },
        )
        .withCredential(ZitadelSignedCredential(signer()))

private fun call(client: ZitadelTokenClient, path: String) {
    if (path == "introspect") {
        client.introspect(ZitadelAccessToken.of("at"))
    } else {
        client.revoke(ZitadelAccessToken.of("at"))
    }
}

class GrantTest {
    @Test
    fun send() {
        val client =
            client(
                ZitadelHttp { request, _ ->
                    val form = form(request)
                    if (
                        "app" != form["client_id"] ||
                            "client_credentials" != form["grant_type"] ||
                            "a b" != form["scope"]
                    ) {
                        json(400, "{\"error\":\"invalid_request\"}")
                    } else {
                        json(
                            200,
                            "{\"access_token\":\"at\",\"token_type\":\"bearer\",\"expires_in\":60,\"scope\":\"a b\"}",
                        )
                    }
                },
                null,
            )
        val set =
            client.request(
                ZitadelServiceGrant(
                    listOf(ZitadelScope.of("a"), ZitadelScope.of("b")),
                    emptyList(),
                ),
            )
        assertEquals("at", set.accessToken.reveal())
        assertNotNull(set.expiresAt)
        assertEquals(2, set.scopes.size)
    }

    @Test
    fun sendIgnoresALifetimeThatNoClockHolds() {
        for (lifetime in listOf("1e300", "-1e300", "1e999")) {
            val body =
                "{\"access_token\":\"at\",\"token_type\":\"bearer\",\"expires_in\":$lifetime}"
            val set =
                client(ZitadelHttp { _, _ -> json(200, body) }, null).request(ZitadelServiceGrant())
            assertNull(set.expiresAt, lifetime)
        }
    }

    @Test
    fun sendRefusals() {
        for (body in
            listOf(
                "{\"access_token\":\"at\",\"token_type\":\"DPoP\"}",
                "{\"token_type\":\"Bearer\"}",
            )) {
            val refused = code {
                client(ZitadelHttp { _, _ -> json(200, body) }, null).request(ZitadelServiceGrant())
            }
            assertEquals(ZitadelErrorCode.TOKEN_INVALID, refused, body)
        }
    }

    @Test
    fun revoke() {
        val client =
            client(
                ZitadelHttp { request, _ ->
                    if (request.url.path == "/revoke" && "rt" == form(request)["token"]) {
                        ZitadelHttpResponse.of(200)
                    } else {
                        json(400, "{\"error\":\"invalid_request\"}")
                    }
                },
                null,
            )
        ZitadelRevocation(client).revoke(ZitadelRefreshToken.of("rt"))
    }

    @Test
    fun renewOnceForParallelCallers() {
        val calls = AtomicInteger()
        val renewer =
            renewer(
                ZitadelHttp { _, _ ->
                    calls.incrementAndGet()
                    json(
                        200,
                        "{\"access_token\":\"new\",\"token_type\":\"Bearer\",\"refresh_token\":\"next\"}",
                    )
                },
            )
        IntStream.range(0, 20).parallel().forEach { _ ->
            assertEquals("next", renewer.renew(held("old")).refreshToken?.reveal())
        }
        assertEquals(1, calls.get())
    }

    @Test
    fun renewRefused() {
        for (error in listOf("invalid_grant", "invalid_request")) {
            val renewer = renewer(ZitadelHttp { _, _ -> json(400, "{\"error\":\"$error\"}") })
            assertEquals(
                ZitadelErrorCode.RENEWAL_REFUSED,
                code { renewer.renew(held("old")) },
                error,
            )
        }
        val down = renewer(ZitadelHttp { _, _ -> ZitadelHttpResponse.of(503) })
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, code { down.renew(held("old")) })
    }

    @Test
    fun parameters() {
        val codeParams: Params = ZitadelCodeGrant("c", "v", "r", emptyList()).parameters()
        assertEquals("v", codeParams.get("code_verifier"))
        assertNull(codeParams.get("resource"))
        assertEquals(
            ZitadelErrorCode.LOGIN_REQUIRED,
            code { ZitadelRefreshGrant(null).parameters() },
        )
        val assertion =
            requireNotNull(
                ZitadelAssertionGrant(signer(), "u", ID, emptyList(), null)
                    .parameters()
                    .get("assertion"),
            )
        assertEquals("u", ZitadelJwt.peek(assertion).text("sub"))
        assertEquals(ID, ZitadelJwt.peek(assertion).text("aud"))
        assertEquals(
            ZitadelErrorCode.CONFIG_INVALID,
            code { ZitadelAssertionGrant(null, null, null, emptyList(), null).parameters() },
        )
    }

    @Test
    fun renewTwoAPIsWithOneUseRefreshTokens() {
        val count = AtomicInteger()
        val renewer =
            renewer(
                ZitadelHttp { request, _ ->
                    synchronized(count) {
                        val form = form(request)
                        val valid = "r" + count.get()
                        if (valid != form["refresh_token"]) {
                            json(400, "{\"error\":\"invalid_grant\"}")
                        } else {
                            json(
                                200,
                                Json.write(
                                    mapOf(
                                        "access_token" to form["resource"],
                                        "token_type" to "Bearer",
                                        "refresh_token" to "r" + count.incrementAndGet(),
                                    ),
                                ),
                            )
                        }
                    }
                },
            )
        IntStream.range(0, 20).parallel().forEach { i ->
            val resource = if (i % 2 == 0) "https://a" else "https://b"
            assertEquals(
                resource,
                renewer.renew(held("r0"), ZitadelResourceUrl.of(resource)).accessToken.reveal(),
            )
        }
        assertEquals(2, count.get())
    }

    @Test
    fun refreshCases() {
        for (one in Json.list(Json.parse(REFRESH_CASES))) {
            val c = Json.map(one)
            val status = (c["status"] as? Number)?.toInt() ?: error("a case has no status")
            val renewer = renewer(ZitadelHttp { _, _ -> json(status, Json.write(c["body"])) })
            if (c["error"] == null) {
                assertEquals(
                    "new",
                    renewer.renew(held("old")).accessToken.reveal(),
                    Json.text(c["name"]),
                )
            } else {
                assertEquals(
                    c["error"],
                    code { renewer.renew(held("old")) }.wire(),
                    Json.text(c["name"]),
                )
            }
        }
    }

    @Test
    fun aDPoPTokenRequest() {
        val calls = AtomicInteger()
        val client =
            dpop(
                listOf("ES256"),
                ZitadelHttp { request, _ ->
                    calls.incrementAndGet()
                    val proof = ZitadelJwt.peek(requireNotNull(request.header("dpop")))
                    if (
                        "POST" != proof.text("htm") ||
                            proof.text("htu")?.endsWith("/token") != true ||
                            proof.get("ath") != null
                    ) {
                        json(400, "{\"error\":\"invalid_dpop_proof\"}")
                    } else if ("n-1" != proof.text("nonce")) {
                        json(400, "{\"error\":\"use_dpop_nonce\"}").withHeader("dpop-nonce", "n-1")
                    } else {
                        json(200, answer("at", "DPoP"))
                    }
                },
            )
        for (want in listOf(2, 3)) {
            assertEquals("at", client.request(ZitadelServiceGrant()).accessToken.reveal())
            assertEquals(want, calls.get())
        }
        client
            .withCredential(ZitadelPublicCredential(ZitadelClientId.of("other")))
            .request(ZitadelServiceGrant())
        assertEquals(4, calls.get())
    }

    @Test
    fun sendsAProof() {
        for (path in listOf("introspect", "revoke")) {
            val calls = mutableListOf<ZitadelHttpRequest>()
            call(signedDpop(calls, listOf("ES256")) { json(200, "{\"active\":true}") }, path)
            assertEquals(1, calls.size)
            val proof = ZitadelJwt.peek(requireNotNull(calls[0].header("dpop")))
            assertEquals("POST", proof.text("htm"))
            assertEquals("$ID/$path", proof.text("htu"))
            assertNull(proof.get("ath"))
            assertNull(proof.get("nonce"))
            assertNull(calls[0].header("authorization"))
        }
    }

    @Test
    fun triesOnceMoreWithTheNonceAndAFreshClientAssertion() {
        for (path in listOf("introspect", "revoke")) {
            val calls = mutableListOf<ZitadelHttpRequest>()
            val client =
                signedDpop(calls, listOf("ES256")) { request ->
                    if (
                        "n-1" ==
                            ZitadelJwt.peek(requireNotNull(request.header("dpop"))).text("nonce")
                    ) {
                        json(200, "{\"active\":true}")
                    } else {
                        json(400, "{\"error\":\"use_dpop_nonce\"}").withHeader("dpop-nonce", "n-1")
                    }
                }
            call(client, path)
            assertEquals(2, calls.size)
            assertEquals(
                "n-1",
                ZitadelJwt.peek(requireNotNull(calls[1].header("dpop"))).text("nonce"),
            )
            assertNotEquals(form(calls[0])["client_assertion"], form(calls[1])["client_assertion"])
            call(client, path)
            assertEquals(3, calls.size)
        }
    }

    @Test
    fun triesOnlyOnceMore() {
        for (path in listOf("introspect", "revoke")) {
            val calls = mutableListOf<ZitadelHttpRequest>()
            val client =
                signedDpop(calls, listOf("ES256")) {
                    json(400, "{\"error\":\"use_dpop_nonce\"}")
                        .withHeader("dpop-nonce", UUID.randomUUID().toString())
                }
            val refused = assertFailsWith<ZitadelAuthException> { call(client, path) }
            assertEquals("use_dpop_nonce", refused.serverError())
            assertEquals(2, calls.size)
        }
    }

    @Test
    fun asksAServerThatListsNoAlgorithm() {
        for (path in listOf("introspect", "revoke")) {
            val calls = mutableListOf<ZitadelHttpRequest>()
            call(signedDpop(calls, emptyList()) { json(200, "{\"active\":true}") }, path)
            assertEquals(1, calls.size)
            assertNotNull(calls[0].header("dpop"))
        }
    }

    @Test
    fun sendsNoProofWithoutDPoP() {
        for (path in listOf("introspect", "revoke")) {
            val calls = mutableListOf<ZitadelHttpRequest>()
            call(
                client(
                    ZitadelHttp { request, _ ->
                        calls.add(request)
                        json(200, "{\"active\":true}")
                    },
                    null,
                ),
                path,
            )
            assertEquals(1, calls.size)
            assertNull(calls[0].header("dpop"))
        }
    }

    @Test
    fun aDPoPClientNeverTakesABearerToken() {
        val calls = AtomicInteger()
        val bearer = ZitadelHttp { _, _ ->
            calls.incrementAndGet()
            json(200, answer("at", "Bearer"))
        }
        assertEquals(
            ZitadelErrorCode.PROOF_INVALID,
            code { dpop(listOf("ES256"), bearer).request(ZitadelServiceGrant()) },
        )
        for (algorithms in listOf<List<String>?>(null, listOf("EdDSA"))) {
            calls.set(0)
            assertEquals(
                ZitadelErrorCode.SERVER_REFUSED,
                code { dpop(algorithms, bearer).request(ZitadelServiceGrant()) },
            )
            assertEquals(0, calls.get())
        }
        calls.set(0)
        val asking =
            dpop(
                listOf("ES256"),
                ZitadelHttp { _, _ ->
                    calls.incrementAndGet()
                    json(400, "{\"error\":\"use_dpop_nonce\"}").withHeader("dpop-nonce", "n")
                },
            )
        assertEquals(
            ZitadelErrorCode.SERVER_REFUSED,
            code { asking.request(ZitadelServiceGrant()) },
        )
        assertEquals(2, calls.get())
    }
}
