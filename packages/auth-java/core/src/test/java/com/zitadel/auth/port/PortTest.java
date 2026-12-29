package com.zitadel.auth.port;

import static org.junit.jupiter.api.Assertions.*;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.telemetry.ZitadelTelemetry;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.util.ArrayList;
import java.util.Map;
import java.util.concurrent.CountDownLatch;
import java.util.stream.IntStream;

class PortTest {
    private final ZitadelFixedClock clock = new ZitadelFixedClock(0);

    @Test
    void expiresAnEntry() {
        var cache = new ZitadelMemoryCache(10, clock);
        cache.put("k", "v", 60);
        assertEquals("v", cache.get("k"));
        clock.advance(java.time.Duration.ofSeconds(60));
        assertNull(cache.get("k"));
    }

    @Test
    void addsOnlyIfAbsent() {
        var cache = new ZitadelMemoryCache(10, clock);
        assertTrue(cache.addIfAbsent("k", 60));
        assertFalse(cache.addIfAbsent("k", 60));
        clock.advance(java.time.Duration.ofHours(1));
        assertTrue(cache.addIfAbsent("k", 60));
    }

    @Test
    void memoryCacheRefusesWhenFull() {
        var cache = new ZitadelMemoryCache(1, clock);
        cache.addIfAbsent("a", 60);
        var error = assertThrows(ZitadelAuthException.class, () -> cache.addIfAbsent("b", 60));
        assertEquals(ZitadelErrorCode.STORE_UNAVAILABLE, error.code());
        clock.advance(java.time.Duration.ofHours(1));
        assertTrue(cache.addIfAbsent("b", 60));
    }

    @Test
    void dropsTheOldestEntryOnPutButFailsClosedOnAdd() {
        var cache = new ZitadelMemoryCache(1, clock);
        cache.put("a", "1", 60);
        assertEquals(ZitadelErrorCode.STORE_UNAVAILABLE,
                assertThrows(ZitadelAuthException.class, () -> cache.addIfAbsent("b", 60)).code());
        cache.put("b", "2", 60);
        assertNull(cache.get("a"));
        assertEquals("2", cache.get("b"));
    }

    @Test
    void neverEvictsAMarkerToMakeRoomForAValue() {
        var cache = new ZitadelMemoryCache(1, clock);
        cache.addIfAbsent("used", 60);
        assertEquals(ZitadelErrorCode.STORE_UNAVAILABLE,
                assertThrows(ZitadelAuthException.class, () -> cache.put("b", "2", 60)).code());
        assertFalse(cache.addIfAbsent("used", 60));
    }

    @Test
    void freesExpiredEntriesBeforeItRefuses() {
        var cache = new ZitadelMemoryCache(1, clock);
        cache.addIfAbsent("a", 1);
        clock.advance(java.time.Duration.ofSeconds(2));
        assertTrue(cache.addIfAbsent("b", 1));
    }

    @Test
    void refusesABadSize() {
        var error = assertThrows(ZitadelAuthException.class, () -> new ZitadelMemoryCache(0, clock));
        assertEquals("maxEntries", error.field());
    }

    @Nested
    class MemoryCacheLimitsAnOwner {
        private final ZitadelQuota quota = new ZitadelQuota("alice", 2);
        private final ZitadelMemoryCache cache = new ZitadelMemoryCache(10, clock);

        @Test
        void refusesANewKeyAtTheLimitAndStillFindsAUsedOne() {
            assertEquals(ZitadelAddOutcome.ADDED, cache.addWithinLimit("a", 10, quota));
            assertEquals(ZitadelAddOutcome.ADDED, cache.addWithinLimit("b", 10, quota));
            assertEquals(ZitadelAddOutcome.OVER_LIMIT, cache.addWithinLimit("c", 10, quota));
            assertEquals(ZitadelAddOutcome.PRESENT, cache.addWithinLimit("a", 10, quota));
        }

        @Test
        void doesNotLimitAnotherOwner() {
            cache.addWithinLimit("a", 10, new ZitadelQuota("alice", 1));
            assertEquals(ZitadelAddOutcome.ADDED, cache.addWithinLimit("b", 10, new ZitadelQuota("bob", 1)));
        }

        @Test
        void freesRoomAsKeysExpire() {
            cache.addWithinLimit("a", 1, quota);
            cache.addWithinLimit("b", 5, quota);
            clock.advance(java.time.Duration.ofSeconds(1));
            assertEquals(ZitadelAddOutcome.ADDED, cache.addWithinLimit("c", 10, quota));
            assertEquals(ZitadelAddOutcome.OVER_LIMIT, cache.addWithinLimit("d", 10, quota));
            clock.advance(java.time.Duration.ofSeconds(4));
            assertEquals(ZitadelAddOutcome.ADDED, cache.addWithinLimit("d", 10, quota));
        }

        @Test
        void failsClosedWhenTheWholeCacheIsFull() {
            var full = new ZitadelMemoryCache(1, clock);
            full.addWithinLimit("a", 10, quota);
            var error = assertThrows(ZitadelAuthException.class, () -> full.addWithinLimit("b", 10, quota));
            assertEquals(ZitadelErrorCode.STORE_UNAVAILABLE, error.code());
        }
    }

    @Test
    void runsFiftyJobsOfOneKey() {
        var locker = new ZitadelMemoryLocker();
        int[] count = {0};
        IntStream.range(0, 50).parallel().forEach(i -> locker.withLock("k", 1, 30, () -> count[0]++));
        assertEquals(50, count[0]);
    }

    @Test
    void givesTryAgainWhenTheWaitRunsOut() throws InterruptedException {
        var locker = new ZitadelMemoryLocker();
        var held = new CountDownLatch(1);
        var release = new CountDownLatch(1);
        var holder = new Thread(() -> locker.withLock("k", 3600, 1, () -> {
            held.countDown();
            try {
                release.await();
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
            }
            return null;
        }));
        holder.start();
        held.await();
        var error = assertThrows(ZitadelAuthException.class, () -> locker.withLock("k", 3600, 0, () -> null));
        assertEquals(ZitadelErrorCode.TRY_AGAIN, error.code());
        release.countDown();
        holder.join();
    }

    @Test
    void runsOneJobAtATimeForAKey() throws InterruptedException {
        var locker = new ZitadelMemoryLocker();
        var order = java.util.Collections.synchronizedList(new java.util.ArrayList<String>());
        var first = new Thread(() -> locker.withLock("k", 30, 1, () -> {
            order.add("start a");
            sleepQuietly();
            order.add("end a");
            return null;
        }));
        var second = new Thread(() -> locker.withLock("k", 30, 1, () -> {
            order.add("start b");
            sleepQuietly();
            order.add("end b");
            return null;
        }));
        first.start();
        second.start();
        first.join();
        second.join();
        assertEquals(4, order.size());
        assertEquals(order.get(0).replace("start", "end"), order.get(1));
        assertEquals(order.get(2).replace("start", "end"), order.get(3));
    }

    @Test
    void releasesTheLockWhenAJobFails() {
        var locker = new ZitadelMemoryLocker();
        assertThrows(IllegalStateException.class,
                () -> locker.withLock("k", 3600, 1, () -> {
                    throw new IllegalStateException("boom");
                }));
        assertEquals(1, locker.withLock("k", 3600, 1, () -> 1));
    }

    @Test
    void keepsTheLockAfterAWaiterGivesUpOnTimeout() throws InterruptedException {
        var locker = new ZitadelMemoryLocker();
        var held = new CountDownLatch(1);
        var release = new CountDownLatch(1);
        var holder = new Thread(() -> locker.withLock("k", 3600, 1, () -> {
            held.countDown();
            try {
                release.await();
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
            }
            return null;
        }));
        holder.start();
        held.await();
        assertEquals(ZitadelErrorCode.TRY_AGAIN,
                assertThrows(ZitadelAuthException.class, () -> locker.withLock("k", 3600, 0, () -> null)).code());
        release.countDown();
        holder.join();
        assertEquals(2, locker.withLock("k", 3600, 1, () -> 2));
    }

    @Test
    void memoryLockerStopsWaitingWhenTheCallerIsInterrupted() throws InterruptedException {
        var locker = new ZitadelMemoryLocker();
        var held = new CountDownLatch(1);
        var release = new CountDownLatch(1);
        var holder = new Thread(() -> locker.withLock("k", 3600, 1, () -> {
            held.countDown();
            try {
                release.await();
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
            }
            return null;
        }));
        holder.start();
        held.await();
        Thread.currentThread().interrupt();
        assertEquals(ZitadelErrorCode.TRY_AGAIN,
                assertThrows(ZitadelAuthException.class, () -> locker.withLock("k", 3600, 5, () -> null)).code());
        assertTrue(Thread.interrupted());
        release.countDown();
        holder.join();
    }

    private static void sleepQuietly() {
        try {
            Thread.sleep(5);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }
    }

    @Nested
    class WithDefaults {
        @Test
        void fillsTheDefaults() {
            var services = ZitadelServices.defaults();
            assertNotNull(services.http());
            assertNotNull(services.cache());
            assertNotNull(services.locker());
            assertNotNull(services.clock());
            assertNotNull(services.random());
            assertEquals(java.time.Duration.ofSeconds(10), services.timeout());
        }

        @Test
        void keepsWhatWasPassed() {
            ZitadelHttpClient http = (request, limit) -> ZitadelHttpResponse.of(200);
            var services = ZitadelServices.builder().http(http).timeout(java.time.Duration.ofSeconds(1)).build();
            assertSame(http, services.http());
            assertEquals(java.time.Duration.ofSeconds(1), services.timeout());
        }

        @Test
        void jdkHttpCutsOffABodyThatTrickles() throws Exception {
            var closed = new CountDownLatch(1);
            try (var server = new java.net.ServerSocket(0)) {
                Thread.ofVirtual().start(() -> {
                    try (var socket = server.accept()) {
                        var out = socket.getOutputStream();
                        socket.getInputStream().read(new byte[4096]);
                        out.write("HTTP/1.1 200 OK\r\ncontent-length: 100000\r\n\r\n".getBytes());
                        while (true) {
                            out.write('a');
                            out.flush();
                            Thread.sleep(50);
                        }
                    } catch (java.io.IOException e) {
                        closed.countDown();
                    } catch (InterruptedException e) {
                        Thread.currentThread().interrupt();
                    }
                });
                var request = ZitadelHttpRequest.of("GET", "http://127.0.0.1:" + server.getLocalPort() + "/");
                assertThrows(java.io.IOException.class,
                        () -> new ZitadelJdkHttp().send(request, java.time.Duration.ofMillis(500)));
                assertTrue(closed.await(10, java.util.concurrent.TimeUnit.SECONDS));
            }
        }
    }

    @Test
    void runsTheWorkUnchangedWhenNothingListens() {
        var attributes = Map.<String, Object>of();
        assertEquals("done", ZitadelTelemetry.NONE.observe("x", attributes, found -> "done"));
    }

    @Test
    void publishesTheOperationToAListener() {
        var attributes = Map.<String, Object>of();
        var seen = new ArrayList<String>();
        ZitadelTelemetry own = new ZitadelTelemetry() {
            @Override
            public <T> T observe(String span, Map<String, Object> values,
                    java.util.function.Function<Map<String, Object>, T> work) {
                seen.add(span);
                return work.apply(values);
            }
        };
        ZitadelServices.builder().telemetry(own).build().telemetry()
                .observe("zitadel.login.start", attributes, found -> null);
        assertEquals(java.util.List.of("zitadel.login.start"), seen);
    }
}
