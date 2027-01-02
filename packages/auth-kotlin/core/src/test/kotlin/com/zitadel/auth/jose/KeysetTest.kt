package com.zitadel.auth.jose

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.identifier.ZitadelKeyId
import com.zitadel.auth.internal.Json
import com.zitadel.auth.port.ZitadelAddOutcome
import com.zitadel.auth.port.ZitadelCache
import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.port.ZitadelMemoryCache
import com.zitadel.auth.port.ZitadelQuota
import com.zitadel.auth.port.ZitadelServices
import java.io.IOException
import java.time.Duration
import java.util.concurrent.CompletableFuture
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executor
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

private const val CACHE_KEY = "zitadel:keys:https://id.example.com/keys"

private val virtualThreads: Executor = Executor { task -> Thread.ofVirtual().start(task) }

private fun document(kid: String): String {
    val jwk = LinkedHashMap<String, Any?>(TestKeys.signer().publicKey.jwk)
    jwk["kid"] = kid
    jwk["alg"] = "ES256"
    return Json.write(mapOf("keys" to listOf(jwk, mapOf("kty" to "new"))))
}

private fun has(keys: List<ZitadelPublicKey>, kid: String): Boolean = keys.any {
    it.keyId?.value == kid
}

private fun withOps(kid: String, operation: String?): Map<String, Any?> {
    val jwk = LinkedHashMap<String, Any?>(TestKeys.signer().publicKey.jwk)
    jwk.remove("key_ops")
    jwk["kid"] = kid
    if (operation != null) {
        jwk["key_ops"] = listOf(operation)
    }
    return jwk
}

private fun unusable(): List<String> {
    val jwk = LinkedHashMap<String, Any?>(TestKeys.signer().publicKey.jwk)
    jwk["use"] = "enc"
    return listOf(
        "{\"keys\":[]}",
        "{}",
        Json.write(mapOf("keys" to listOf(jwk, mapOf("kty" to "new")))),
        Json.write(mapOf("keys" to listOf(withOps("no", "sign")))),
    )
}

private class FailingCache : ZitadelCache {
    override fun get(key: String): String? = throw IllegalStateException("down")

    override fun put(key: String, value: String, lifeSeconds: Long) {
        throw IllegalStateException("down")
    }

    override fun addIfAbsent(key: String, lifeSeconds: Long): Boolean =
        throw IllegalStateException("down")

    override fun addWithinLimit(
        key: String,
        lifeSeconds: Long,
        quota: ZitadelQuota,
    ): ZitadelAddOutcome = throw IllegalStateException("down")
}

class KeysetTest {
    private val clock = ZitadelFixedClock(1000)
    private val calls = AtomicInteger()
    private val served = AtomicReference(document("k1"))

    private fun newSet(http: ZitadelHttp, cache: ZitadelMemoryCache): ZitadelKeySet =
        ZitadelKeySet(
            "https://id.example.com/keys",
            ZitadelServices.builder().http(http).cache(cache).clock(clock).build(),
        )

    private fun serving(): ZitadelHttp = ZitadelHttp { _, _ ->
        calls.incrementAndGet()
        ZitadelHttpResponse.json(200, served.get())
    }

    @Test
    fun keySetCachesAndLimitsRequests() {
        val set = newSet(serving(), ZitadelMemoryCache(10, clock))
        for (i in 0 until 3) {
            assertTrue(has(set.keys("k1"), "k1"))
        }
        for (i in 0 until 3) {
            assertFalse(has(set.keys("unknown"), "unknown"))
        }
        assertTrue(calls.get() <= 2, "calls ${calls.get()}")
        clock.advance(Duration.ofMinutes(11))
        val before = calls.get()
        set.keys("k1")
        assertEquals(before + 1, calls.get())
    }

    @Test
    fun keySetAnswersAKnownKeyWhileAnotherRequestFetches() {
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val set =
            newSet(
                ZitadelHttp { _, _ ->
                    if (calls.incrementAndGet() > 1) {
                        entered.countDown()
                        try {
                            release.await(30, TimeUnit.SECONDS)
                        } catch (e: InterruptedException) {
                            Thread.currentThread().interrupt()
                        }
                    }
                    ZitadelHttpResponse.json(200, served.get())
                },
                ZitadelMemoryCache(10, clock),
            )
        set.keys("k1")
        clock.advance(Duration.ofMinutes(11))
        val fetching = CompletableFuture.supplyAsync({ set.keys("k1") }, virtualThreads)
        assertTrue(entered.await(10, TimeUnit.SECONDS))
        for (kid in listOf<String?>("k1", null)) {
            val found = CompletableFuture.supplyAsync({ set.keys(kid) }, virtualThreads)
            assertTrue(has(found.get(5, TimeUnit.SECONDS), "k1"))
        }
        release.countDown()
        fetching.get(10, TimeUnit.SECONDS)
    }

    @Test
    fun readsTheServerForAKeyThatTheSharedCacheDoesNotHave() {
        val shared = ZitadelMemoryCache(10, clock)
        served.set(document("1"))
        newSet(serving(), shared).keys("1")
        served.set(document("2"))
        val second = newSet(serving(), shared)
        val first = CompletableFuture.supplyAsync({ second.keys("1") }, virtualThreads)
        val found = CompletableFuture.supplyAsync({ second.keys("2") }, virtualThreads)
        first.get(10, TimeUnit.SECONDS)
        assertTrue(has(found.get(10, TimeUnit.SECONDS), "2"))
        assertEquals(2, calls.get())
    }

    @Test
    fun readsAKeySetThatStartsWithAByteOrderMark() {
        served.set("\uFEFF" + document("k1"))
        assertTrue(has(newSet(serving(), ZitadelMemoryCache(10, clock)).keys("k1"), "k1"))
    }

    @Test
    fun leavesOutAKeyWithAnEmptyOrAnOddAlgorithm() {
        for (algorithm in listOf<Any>("", 5)) {
            val jwk = LinkedHashMap<String, Any?>(TestKeys.signer().publicKey.jwk)
            jwk["kid"] = "odd"
            jwk["alg"] = algorithm
            served.set(Json.write(mapOf("keys" to listOf(jwk))))
            val set = newSet(serving(), ZitadelMemoryCache(10, clock))
            val error = assertFailsWith<ZitadelAuthException>("alg $algorithm") { set.keys(null) }
            assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code())
        }
    }

    @Test
    fun skipsAKeyWhoseKeyOpsLacksVerify() {
        served.set(
            Json.write(
                mapOf(
                    "keys" to
                        listOf(
                            withOps("no", "sign"),
                            withOps("yes", "verify"),
                            withOps("plain", null),
                        ),
                ),
            ),
        )
        val found = newSet(serving(), ZitadelMemoryCache(10, clock)).keys(null)
        assertEquals(listOf("yes", "plain"), found.mapNotNull { it.keyId?.value })
    }

    @Test
    fun keepsTheKeysForAnAnswerWithoutAUsableKey() {
        for (body in unusable()) {
            served.set(document("k1"))
            calls.set(0)
            val shared = ZitadelMemoryCache(10, clock)
            val set = newSet(serving(), shared)
            set.keys("k1")
            val stored = shared.get(CACHE_KEY)
            served.set(body)
            clock.advance(Duration.ofSeconds(31))
            for (i in 0 until 2) {
                val error = assertFailsWith<ZitadelAuthException>(body) { set.keys("new") }
                assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code())
            }
            assertTrue(has(set.keys("k1"), "k1"), body)
            assertEquals(stored, shared.get(CACHE_KEY))
            assertEquals(2, calls.get())
        }
    }

    @Test
    fun failsTheFirstLoadWithoutAUsableKey() {
        for (body in unusable()) {
            served.set(body)
            val shared = ZitadelMemoryCache(10, clock)
            val error =
                assertFailsWith<ZitadelAuthException>(body) { newSet(serving(), shared).keys(null) }
            assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code())
            assertNull(shared.get(CACHE_KEY))
        }
    }

    @Test
    fun readsTheServerWhenTheCacheHoldsNoUsableKey() {
        for (body in unusable()) {
            val shared = ZitadelMemoryCache(10, clock)
            shared.put(CACHE_KEY, body, 60L)
            calls.set(0)
            assertTrue(has(newSet(serving(), shared).keys("k1"), "k1"), body)
            assertEquals(1, calls.get())
        }
    }

    @Test
    fun usesKeysFor24HoursAfterTheirFetch() {
        val down = AtomicBoolean()
        val http = ZitadelHttp { _, _ ->
            if (down.get()) ZitadelHttpResponse.of(500)
            else ZitadelHttpResponse.json(200, served.get())
        }
        val shared = ZitadelMemoryCache(10, clock)
        val first = newSet(http, shared)
        first.keys("k1")
        down.set(true)
        clock.advance(Duration.ofHours(23))
        val second = newSet(http, shared)
        assertTrue(has(second.keys("k1"), "k1"))
        clock.advance(Duration.ofSeconds(3599))
        assertTrue(has(first.keys("k1"), "k1"))
        clock.advance(Duration.ofSeconds(2))
        for (held in listOf(first, second)) {
            val error = assertFailsWith<ZitadelAuthException> { held.keys("k1") }
            assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code())
        }
    }

    @Test
    fun keySetUnavailable() {
        val set =
            newSet(
                ZitadelHttp { _, _ -> ZitadelHttpResponse.of(500) },
                ZitadelMemoryCache(10, clock),
            )
        val error = assertFailsWith<ZitadelAuthException> { set.keys("k") }
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code())
    }

    @Test
    fun fixedKeySet() {
        val key = ZitadelPublicKey(TestKeys.signer().publicKey.jwk, "ES256", ZitadelKeyId.of("a"))
        val jwt = ZitadelJwt()
        val signer = TestKeys.signer()
        val token = jwt.sign(emptyMap(), signer)
        assertFailsWith<ZitadelAuthException> {
            jwt.verify(token, { _ -> listOf(key) }, ZitadelJwtExpectation.any().expiryOptional())
        }
        assertEquals("ES256", key.algorithm)
    }

    @Test
    fun keySetLoad() {
        val set =
            newSet(
                ZitadelHttp { _, _ -> throw IOException("refused") },
                ZitadelMemoryCache(10, clock),
            )
        val error = assertFailsWith<ZitadelAuthException> { set.keys(null) }
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code())
    }

    @Test
    fun keySetFetchesARotatedKeyAfterTheSharedCache() {
        for (ids in listOf(listOf("new"), listOf("old", "new"))) {
            val shared = ZitadelMemoryCache(10, clock)
            served.set(document("old"))
            newSet(serving(), shared).keys(null)
            served.set(document("new"))
            val set = newSet(serving(), shared)
            for (id in ids) {
                assertTrue(has(set.keys(id), id), ids.toString())
            }
        }
    }

    @Test
    fun keySetLoadWithAFailingCache() {
        served.set(document("k1"))
        val set =
            ZitadelKeySet(
                "https://id.example.com/keys",
                ZitadelServices.builder()
                    .http(serving())
                    .cache(FailingCache())
                    .clock(clock)
                    .build(),
            )
        assertTrue(has(set.keys("k1"), "k1"))
    }
}
