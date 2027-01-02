package com.zitadel.auth.metadata

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Json
import com.zitadel.auth.port.ZitadelAddOutcome
import com.zitadel.auth.port.ZitadelCache
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.port.ZitadelQuota
import com.zitadel.auth.port.ZitadelServices
import java.io.IOException
import java.time.Duration
import java.time.Instant
import java.util.concurrent.CompletableFuture
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue

private const val ISSUER = "https://id.example.com"

private val PATHS =
    listOf("/.well-known/openid-configuration", "/.well-known/oauth-authorization-server")

private val METADATA_CASES =
    "[{\"name\":\"v4\",\"issuer\":\"https://zitadel.example.com\",\"document\":{\"issuer\":\"https://zita" +
        "del.example.com\",\"authorization_endpoint\":\"https://zitadel.example.com/oauth/v2/authorize\",\"to" +
        "ken_endpoint\":\"https://zitadel.example.com/oauth/v2/token\",\"jwks_uri\":\"https://zitadel.example" +
        ".com/oauth/v2/keys\",\"introspection_endpoint\":\"https://zitadel.example.com/oauth/v2/introspect\"," +
        "\"end_session_endpoint\":\"https://zitadel.example.com/oidc/v1/end_session\"},\"error\":null},{\"nam" +
        "e\":\"v5\",\"issuer\":\"https://zitadel.example.com/project\",\"document\":{\"issuer\":\"https://zit" +
        "adel.example.com/project\",\"authorization_endpoint\":\"https://zitadel.example.com/project/oauth/v2" +
        "/authorize\",\"token_endpoint\":\"https://zitadel.example.com/project/oauth/v2/token\",\"jwks_uri\":" +
        "\"https://zitadel.example.com/project/oauth/v2/keys\",\"authorization_response_iss_parameter_support" +
        "ed\":true,\"client_id_metadata_document_supported\":true,\"code_challenge_methods_supported\":[\"S25" +
        "6\"]},\"error\":null},{\"name\":\"loopback\",\"issuer\":\"http://localhost:8080\",\"document\":{\"is" +
        "suer\":\"http://localhost:8080\",\"authorization_endpoint\":\"http://localhost:8080/oauth/v2/authori" +
        "ze\",\"token_endpoint\":\"http://localhost:8080/oauth/v2/token\",\"jwks_uri\":\"http://localhost:808" +
        "0/oauth/v2/keys\"},\"error\":null},{\"name\":\"other issuer\",\"issuer\":\"https://zitadel.example.c" +
        "om\",\"document\":{\"issuer\":\"https://zitadel.example.com/\",\"authorization_endpoint\":\"https://" +
        "zitadel.example.com//oauth/v2/authorize\",\"token_endpoint\":\"https://zitadel.example.com//oauth/v2" +
        "/token\",\"jwks_uri\":\"https://zitadel.example.com//oauth/v2/keys\"},\"error\":\"config_invalid\"}" +
        ",{\"name\":\"plain endpoint\",\"issuer\":\"https://zitadel.example.com\",\"document\":{\"issuer\":\"" +
        "https://zitadel.example.com\",\"authorization_endpoint\":\"https://zitadel.example.com/oauth/v2/auth" +
        "orize\",\"token_endpoint\":\"http://zitadel.example.com/token\",\"jwks_uri\":\"https://zitadel.examp" +
        "le.com/oauth/v2/keys\"},\"error\":\"server_refused\"},{\"name\":\"not an object\",\"issuer\":\"https" +
        "://zitadel.example.com\",\"document\":[1],\"error\":\"server_refused\"}]"

private class MetadataFixedClock(private var current: Instant) : ZitadelClock {
    override fun now(): Instant = current

    fun advance(by: Duration) {
        current = current.plus(by)
    }
}

private class FailingCache : ZitadelCache {
    override fun get(key: String): String? {
        throw IllegalStateException("down")
    }

    override fun put(key: String, value: String, lifeSeconds: Long) {
        throw IllegalStateException("down")
    }

    override fun addIfAbsent(key: String, lifeSeconds: Long): Boolean {
        throw IllegalStateException("down")
    }

    override fun addWithinLimit(
        key: String,
        lifeSeconds: Long,
        quota: ZitadelQuota,
    ): ZitadelAddOutcome {
        throw IllegalStateException("down")
    }
}

private val GOOD = ZitadelHttp { _, _ ->
    ZitadelHttpResponse.json(200, "{\"issuer\":\"$ISSUER\",\"token_endpoint\":\"$ISSUER/token\"}")
}

private class Server {
    val clock = MetadataFixedClock(Instant.ofEpochSecond(1000))
    val requests = AtomicInteger()

    @Volatile var answer: ZitadelHttp = GOOD

    val discovery =
        ZitadelDiscovery(
            ZitadelServices.builder()
                .clock(clock)
                .http { request, timeout ->
                    requests.incrementAndGet()
                    answer.send(request, timeout)
                }
                .build(),
        )
}

private fun discoveryOf(http: ZitadelHttp): ZitadelDiscovery =
    ZitadelDiscovery(ZitadelServices.builder().http(http).build())

private fun expired(): Server {
    val server = Server()
    server.discovery.discover(ISSUER)
    server.clock.advance(Duration.ofSeconds(3601))
    return server
}

private fun code(server: Server): ZitadelErrorCode =
    assertFailsWith<ZitadelAuthException> { server.discovery.discover(ISSUER) }.code()

class MetadataTest {
    @Test
    fun metadataVectors() {
        for (one in Json.list(Json.parse(METADATA_CASES))) {
            val c = Json.map(one)
            val issuer = checkNotNull(Json.text(c["issuer"]))
            val name = Json.text(c["name"])
            if (c["error"] == null) {
                ZitadelServerMetadata.parse(c["document"], issuer)
            } else {
                val thrown =
                    assertFailsWith<ZitadelAuthException>(name) {
                        ZitadelServerMetadata.parse(c["document"], issuer)
                    }
                assertEquals(c["error"], thrown.code().wire(), name)
            }
        }
    }

    @Test
    fun discoverCachesAndFallsBack() {
        for (path in PATHS) {
            val calls = AtomicInteger()
            val discovery = discoveryOf { request, _ ->
                if (request.url.path != path) {
                    ZitadelHttpResponse.of(404)
                } else {
                    calls.incrementAndGet()
                    ZitadelHttpResponse.json(
                        200,
                        "{\"issuer\":\"$ISSUER\",\"token_endpoint\":\"$ISSUER/token\"," +
                            "\"authorization_response_iss_parameter_supported\":true}",
                    )
                }
            }
            for (i in 0 until 2) {
                val found = discovery.discover(ISSUER)
                assertEquals("$ISSUER/token", found.tokenEndpoint, path)
                assertTrue(found.authorizationResponseIssParameterSupported)
            }
            assertEquals(1, calls.get(), path)
        }
    }

    @Test
    fun parseRefusals() {
        listOf(
                "{\"issuer\":\"https://id.example.com/\"}" to ZitadelErrorCode.CONFIG_INVALID,
                "{\"issuer\":\"https://other.example.com\"}" to ZitadelErrorCode.ISSUER_MISMATCH,
                "{\"issuer\":\"https://id.example.com\",\"token_endpoint\":\"http://evil.example\"}" to
                    ZitadelErrorCode.SERVER_REFUSED,
            )
            .forEach { (body, want) ->
                val thrown =
                    assertFailsWith<ZitadelAuthException>(body) {
                        ZitadelServerMetadata.parse(Json.parse(body), ISSUER)
                    }
                assertEquals(want, thrown.code(), body)
            }
        val discovery = discoveryOf { _, _ -> ZitadelHttpResponse.of(200, "nope") }
        assertFailsWith<ZitadelAuthException> { discovery.discover(ISSUER) }
    }

    @Test
    fun documentRoundTrip() {
        val found =
            ZitadelServerMetadata.parse(
                Json.parse(
                    """{"issuer":"https://id.example.com","token_endpoint":"https://id.example.com/token",""" +
                        """"jwks_uri":"https://id.example.com/keys","dpop_signing_alg_values_supported":["ES256"]}""",
                ),
                ISSUER,
            )
        assertEquals(ISSUER, found.issuer)
        assertEquals("$ISSUER/token", found.tokenEndpoint)
        assertEquals("$ISSUER/keys", found.keysUrl)
        assertEquals(listOf("ES256"), found.dpopSigningAlgValuesSupported)
    }

    @Test
    fun aServerThatIsDownIsNotARefusal() {
        for (down in PATHS) {
            val discovery = discoveryOf { request, _ ->
                ZitadelHttpResponse.of(if (request.url.path == down) 503 else 404)
            }
            val thrown = assertFailsWith<ZitadelAuthException>(down) { discovery.discover(ISSUER) }
            assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, thrown.code(), down)
        }
    }

    @Test
    fun oldCopyOnATemporaryFailure() {
        val failures =
            listOf(
                ZitadelHttp { _, _ -> ZitadelHttpResponse.of(503) },
                ZitadelHttp { _, _ -> ZitadelHttpResponse.of(429) },
                ZitadelHttp { _, _ -> throw IOException("offline") },
            )
        for (failure in failures) {
            val server = expired()
            server.answer = failure
            assertEquals(ISSUER, server.discovery.discover(ISSUER).issuer)
            val asked = server.requests.get()
            server.clock.advance(Duration.ofSeconds(29))
            assertEquals(ISSUER, server.discovery.discover(ISSUER).issuer)
            assertEquals(asked, server.requests.get())
            server.clock.advance(Duration.ofSeconds(1))
            server.answer = GOOD
            server.discovery.discover(ISSUER)
            assertEquals(asked + 1, server.requests.get())
        }
    }

    @Test
    fun oldCopyIsNotWaitedFor() {
        val server = expired()
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        server.answer = ZitadelHttp { request, timeout ->
            entered.countDown()
            try {
                release.await(5, TimeUnit.SECONDS)
            } catch (e: InterruptedException) {
                throw IOException(e)
            }
            GOOD.send(request, timeout)
        }
        val first = CompletableFuture.supplyAsync { server.discovery.discover(ISSUER) }
        assertTrue(entered.await(5, TimeUnit.SECONDS))
        assertEquals(ISSUER, server.discovery.discover(ISSUER).issuer)
        release.countDown()
        first.get(5, TimeUnit.SECONDS)
        assertEquals(2, server.requests.get())
    }

    @Test
    fun oldCopyIsDroppedOnAnInvalidAnswer() {
        listOf(
                ZitadelHttpResponse.of(200, "{\"issuer\":\"x\"}") to
                    ZitadelErrorCode.ISSUER_MISMATCH,
                ZitadelHttpResponse.of(200, "{\"issuer\":\"$ISSUER\"}") to
                    ZitadelErrorCode.SERVER_REFUSED,
                ZitadelHttpResponse.of(200, "<html>") to ZitadelErrorCode.SERVER_UNAVAILABLE,
                ZitadelHttpResponse.of(404) to ZitadelErrorCode.SERVER_REFUSED,
            )
            .forEach { (answer, want) ->
                val server = expired()
                server.answer = ZitadelHttp { _, _ -> answer }
                assertEquals(want, code(server))
                server.answer = ZitadelHttp { _, _ -> ZitadelHttpResponse.of(503) }
                assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, code(server))
            }
    }

    @Test
    fun noOldCopyAfterADayOrAtTheFirstLoad() {
        val late = expired()
        late.clock.advance(Duration.ofSeconds(86_400L - 3601L))
        for (server in listOf(late, Server())) {
            server.answer = ZitadelHttp { _, _ -> ZitadelHttpResponse.of(503) }
            assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, code(server))
        }
    }

    @Test
    fun aFailingCacheCountsAsEmptyAndTakesNothing() {
        val requests = AtomicInteger()
        val discovery =
            ZitadelDiscovery(
                ZitadelServices.builder()
                    .cache(FailingCache())
                    .http { request, timeout ->
                        requests.incrementAndGet()
                        GOOD.send(request, timeout)
                    }
                    .build(),
            )
        discovery.discover(ISSUER)
        assertEquals(ISSUER, discovery.discover(ISSUER).issuer)
        assertEquals(2, requests.get())
    }

    @Test
    fun anUnreadableCacheEntryIsReadAgain() {
        for (entry in listOf("not JSON", """{"until":9999999999,"document":{"issuer":"x"}}""")) {
            val requests = AtomicInteger()
            val services =
                ZitadelServices.builder()
                    .http { request, timeout ->
                        requests.incrementAndGet()
                        GOOD.send(request, timeout)
                    }
                    .build()
            services.cache.put("zitadel:metadata:$ISSUER", entry, 60L)
            assertEquals(ISSUER, ZitadelDiscovery(services).discover(ISSUER).issuer)
            assertEquals(1, requests.get())
        }
    }
}
