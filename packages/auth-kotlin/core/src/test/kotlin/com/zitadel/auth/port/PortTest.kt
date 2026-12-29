package com.zitadel.auth.port

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.telemetry.ZitadelTelemetry
import java.io.IOException
import java.net.ServerSocket
import java.time.Duration
import java.time.Instant
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.stream.IntStream
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue
import org.junit.jupiter.api.Nested

private class PortFixedClock(epochSecond: Long) : ZitadelClock {
    @Volatile private var current: Instant = Instant.ofEpochSecond(epochSecond)

    override fun now(): Instant = current

    fun advance(by: Duration) {
        current = current.plus(by)
    }
}

class PortTest {
    private val clock = PortFixedClock(0)

    @Test
    fun memoryCacheExpires() {
        val cache = ZitadelMemoryCache(10, clock)
        cache.put("k", "v", 60)
        assertEquals("v", cache.get("k"))
        clock.advance(Duration.ofSeconds(60))
        assertNull(cache.get("k"))
    }

    @Test
    fun memoryCacheAddIfAbsent() {
        val cache = ZitadelMemoryCache(10, clock)
        assertTrue(cache.addIfAbsent("k", 60))
        assertFalse(cache.addIfAbsent("k", 60))
        clock.advance(Duration.ofHours(1))
        assertTrue(cache.addIfAbsent("k", 60))
    }

    @Test
    fun memoryCacheRefusesWhenFull() {
        val cache = ZitadelMemoryCache(1, clock)
        cache.addIfAbsent("a", 60)
        val error = assertFailsWith<ZitadelAuthException> { cache.addIfAbsent("b", 60) }
        assertEquals(ZitadelErrorCode.STORE_UNAVAILABLE, error.code())
        clock.advance(Duration.ofHours(1))
        assertTrue(cache.addIfAbsent("b", 60))
    }

    @Nested
    inner class MemoryCacheLimitsAnOwner {
        private val quota = ZitadelQuota("alice", 2)
        private val cache = ZitadelMemoryCache(10, clock)

        @Test
        fun refusesANewKeyAtTheLimitAndStillFindsAUsedOne() {
            assertEquals(ZitadelAddOutcome.ADDED, cache.addWithinLimit("a", 10, quota))
            assertEquals(ZitadelAddOutcome.ADDED, cache.addWithinLimit("b", 10, quota))
            assertEquals(ZitadelAddOutcome.OVER_LIMIT, cache.addWithinLimit("c", 10, quota))
            assertEquals(ZitadelAddOutcome.PRESENT, cache.addWithinLimit("a", 10, quota))
        }

        @Test
        fun doesNotLimitAnotherOwner() {
            cache.addWithinLimit("a", 10, ZitadelQuota("alice", 1))
            assertEquals(
                ZitadelAddOutcome.ADDED,
                cache.addWithinLimit("b", 10, ZitadelQuota("bob", 1)),
            )
        }

        @Test
        fun freesRoomAsKeysExpire() {
            cache.addWithinLimit("a", 1, quota)
            cache.addWithinLimit("b", 5, quota)
            clock.advance(Duration.ofSeconds(1))
            assertEquals(ZitadelAddOutcome.ADDED, cache.addWithinLimit("c", 10, quota))
            assertEquals(ZitadelAddOutcome.OVER_LIMIT, cache.addWithinLimit("d", 10, quota))
            clock.advance(Duration.ofSeconds(4))
            assertEquals(ZitadelAddOutcome.ADDED, cache.addWithinLimit("d", 10, quota))
        }

        @Test
        fun failsClosedWhenTheWholeCacheIsFull() {
            val full = ZitadelMemoryCache(1, clock)
            full.addWithinLimit("a", 10, quota)
            val error =
                assertFailsWith<ZitadelAuthException> { full.addWithinLimit("b", 10, quota) }
            assertEquals(ZitadelErrorCode.STORE_UNAVAILABLE, error.code())
        }
    }

    @Test
    fun memoryLockerRunsOneAtATime() {
        val locker = ZitadelMemoryLocker()
        val count = IntArray(1)
        IntStream.range(0, 50).parallel().forEach { _ ->
            locker.withLock("k", 1, 30) { count[0]++ }
        }
        assertEquals(50, count[0])
    }

    @Test
    fun memoryLockerWaiterGivesUp() {
        val locker = ZitadelMemoryLocker()
        val held = CountDownLatch(1)
        val release = CountDownLatch(1)
        val holder = Thread {
            locker.withLock("k", 3600, 1) {
                held.countDown()
                try {
                    release.await()
                } catch (e: InterruptedException) {
                    Thread.currentThread().interrupt()
                }
                null
            }
        }
        holder.start()
        held.await()
        val error = assertFailsWith<ZitadelAuthException> { locker.withLock("k", 3600, 0) { null } }
        assertEquals(ZitadelErrorCode.TRY_AGAIN, error.code())
        release.countDown()
        holder.join()
    }

    @Nested
    inner class WithDefaults {
        @Test
        fun withDefaults() {
            val services = ZitadelServices.defaults()
            assertNotNull(services.http)
            assertNotNull(services.cache)
            assertNotNull(services.locker)
            assertNotNull(services.clock)
            assertNotNull(services.random)
            assertEquals(Duration.ofSeconds(10), services.timeout)
        }

        @Test
        fun jdkHttpCutsOffABodyThatTrickles() {
            val closed = CountDownLatch(1)
            ServerSocket(0).use { server ->
                Thread.ofVirtual().start {
                    try {
                        server.accept().use { socket ->
                            val out = socket.getOutputStream()
                            socket.getInputStream().read(ByteArray(4096))
                            out.write(
                                "HTTP/1.1 200 OK\r\ncontent-length: 100000\r\n\r\n".toByteArray(),
                            )
                            while (true) {
                                out.write('a'.code)
                                out.flush()
                                Thread.sleep(50)
                            }
                        }
                    } catch (e: IOException) {
                        closed.countDown()
                    } catch (e: InterruptedException) {
                        Thread.currentThread().interrupt()
                    }
                }
                val request = ZitadelHttpRequest.of("GET", "http://127.0.0.1:${server.localPort}/")
                assertFailsWith<IOException> {
                    ZitadelJdkHttp().send(request, Duration.ofMillis(500))
                }
                assertTrue(closed.await(10, TimeUnit.SECONDS))
            }
        }
    }

    @Test
    fun observe() {
        val attributes = mutableMapOf<String, Any>()
        assertEquals("done", ZitadelTelemetry.NONE.observe("x", attributes) { "done" })
        val seen = mutableListOf<String>()
        val own =
            object : ZitadelTelemetry {
                override fun <T> observe(
                    span: String,
                    values: MutableMap<String, Any>,
                    work: (MutableMap<String, Any>) -> T,
                ): T {
                    seen.add(span)
                    return work(values)
                }
            }
        ZitadelServices.builder().telemetry(own).build().telemetry.observe(
            "zitadel.login.start",
            attributes,
        ) {
            null
        }
        assertEquals(listOf("zitadel.login.start"), seen)
    }
}
