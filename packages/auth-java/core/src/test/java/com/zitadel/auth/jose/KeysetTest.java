package com.zitadel.auth.jose;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.TestKeys;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelKeyId;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelAddOutcome;
import com.zitadel.auth.port.ZitadelCache;
import com.zitadel.auth.port.ZitadelHttpClient;
import com.zitadel.auth.port.ZitadelQuota;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.port.ZitadelMemoryCache;
import com.zitadel.auth.port.ZitadelServices;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.io.IOException;
import java.time.Duration;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicReference;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;

class KeysetTest {
    private final ZitadelFixedClock clock = new ZitadelFixedClock(1000);
    private final AtomicInteger calls = new AtomicInteger();
    private final AtomicReference<String> served = new AtomicReference<>(document("k1"));

    private static String document(String kid) {
        var jwk = new LinkedHashMap<>(TestKeys.signer().publicKey().jwk());
        jwk.put("kid", kid);
        jwk.put("alg", "ES256");
        return Json.write(Map.of("keys", List.of(jwk, Map.of("kty", "new"))));
    }

    private ZitadelKeySet set(ZitadelHttpClient http, ZitadelMemoryCache cache) {
        return new ZitadelKeySet("https://id.example.com/keys",
                ZitadelServices.builder().http(http).cache(cache).clock(clock).build());
    }

    private ZitadelHttpClient serving() {
        return (request, timeout) -> {
            calls.incrementAndGet();
            return ZitadelHttpResponse.json(200, served.get());
        };
    }

    private static boolean has(List<ZitadelPublicKey> keys, String kid) {
        return keys.stream().anyMatch(k -> k.keyId() != null && k.keyId().value().equals(kid));
    }

    @Nested
    class KeySetCachesAndLimitsRequests {
        @Test
        void keySetCachesAndLimitsRequests() {
            var set = set(serving(), new ZitadelMemoryCache(10, clock));
            for (int i = 0; i < 3; i++) {
                assertTrue(has(set.keys("k1"), "k1"));
            }
            for (int i = 0; i < 3; i++) {
                assertFalse(has(set.keys("unknown"), "unknown"));
            }
            assertTrue(calls.get() <= 2, "calls " + calls);
            clock.advance(Duration.ofMinutes(11));
            int before = calls.get();
            set.keys("k1");
            assertEquals(before + 1, calls.get());
        }

        @Test
        void keySetAnswersAKnownKeyWhileAnotherRequestFetches() throws Exception {
            var entered = new CountDownLatch(1);
            var release = new CountDownLatch(1);
            var set = set((request, timeout) -> {
                if (calls.incrementAndGet() > 1) {
                    entered.countDown();
                    try {
                        release.await(30, TimeUnit.SECONDS);
                    } catch (InterruptedException e) {
                        Thread.currentThread().interrupt();
                    }
                }
                return ZitadelHttpResponse.json(200, served.get());
            }, new ZitadelMemoryCache(10, clock));
            set.keys("k1");
            clock.advance(Duration.ofMinutes(11));
            var fetching = CompletableFuture.supplyAsync(() -> set.keys("k1"), Thread.ofVirtual()::start);
            assertTrue(entered.await(10, TimeUnit.SECONDS));
            for (var kid : new String[] {"k1", null}) {
                var found = CompletableFuture.supplyAsync(() -> set.keys(kid), Thread.ofVirtual()::start);
                assertTrue(has(found.get(5, TimeUnit.SECONDS), "k1"));
            }
            release.countDown();
            fetching.get(10, TimeUnit.SECONDS);
        }

        @Test
        void readsTheServerForAKeyThatTheSharedCacheDoesNotHave() throws Exception {
            var shared = new ZitadelMemoryCache(10, clock);
            served.set(document("1"));
            set(serving(), shared).keys("1");
            served.set(document("2"));
            var second = set(serving(), shared);
            var first = CompletableFuture.supplyAsync(() -> second.keys("1"), Thread.ofVirtual()::start);
            var found = CompletableFuture.supplyAsync(() -> second.keys("2"), Thread.ofVirtual()::start);
            first.get(10, TimeUnit.SECONDS);
            assertTrue(has(found.get(10, TimeUnit.SECONDS), "2"));
            assertEquals(2, calls.get());
        }
    }

    @Test
    void readsAKeySetThatStartsWithAByteOrderMark() {
        served.set("\uFEFF" + document("k1"));
        assertTrue(has(set(serving(), new ZitadelMemoryCache(10, clock)).keys("k1"), "k1"));
    }

    @Test
    void leavesOutAKeyWithAnEmptyOrAnOddAlgorithm() {
        for (Object algorithm : new Object[] {"", 5}) {
            var jwk = new LinkedHashMap<>(TestKeys.signer().publicKey().jwk());
            jwk.put("kid", "odd");
            jwk.put("alg", algorithm);
            served.set(Json.write(Map.of("keys", List.of(jwk))));
            var set = set(serving(), new ZitadelMemoryCache(10, clock));
            var error = assertThrows(ZitadelAuthException.class, () -> set.keys(null), "alg " + algorithm);
            assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code());
        }
    }

    private static List<String> unusable() {
        var jwk = new LinkedHashMap<>(TestKeys.signer().publicKey().jwk());
        jwk.put("use", "enc");
        return List.of("{\"keys\":[]}", "{}", Json.write(Map.of("keys", List.of(jwk, Map.of("kty", "new")))),
                Json.write(Map.of("keys", List.of(withOps("no", "sign")))));
    }

    private static Map<String, Object> withOps(String kid, String operation) {
        var jwk = new LinkedHashMap<>(TestKeys.signer().publicKey().jwk());
        jwk.remove("key_ops");
        jwk.put("kid", kid);
        if (operation != null) {
            jwk.put("key_ops", List.of(operation));
        }
        return jwk;
    }

    @Test
    void skipsAKeyWhoseKeyOpsLacksVerify() {
        served.set(Json.write(Map.of("keys",
                List.of(withOps("no", "sign"), withOps("yes", "verify"), withOps("plain", null)))));
        var found = set(serving(), new ZitadelMemoryCache(10, clock)).keys(null);
        assertEquals(List.of("yes", "plain"), found.stream().map(k -> k.keyId().value()).toList());
    }

    private static final String CACHE_KEY = "zitadel:keys:https://id.example.com/keys";

    @Test
    void keepsTheKeysForAnAnswerWithoutAUsableKey() {
        for (String body : unusable()) {
            served.set(document("k1"));
            calls.set(0);
            var shared = new ZitadelMemoryCache(10, clock);
            var set = set(serving(), shared);
            set.keys("k1");
            var stored = shared.get(CACHE_KEY);
            served.set(body);
            clock.advance(Duration.ofSeconds(31));
            for (int i = 0; i < 2; i++) {
                var error = assertThrows(ZitadelAuthException.class, () -> set.keys("new"), body);
                assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code());
            }
            assertTrue(has(set.keys("k1"), "k1"), body);
            assertEquals(stored, shared.get(CACHE_KEY));
            assertEquals(2, calls.get());
        }
    }

    @Test
    void failsTheFirstLoadWithoutAUsableKey() {
        for (String body : unusable()) {
            served.set(body);
            var shared = new ZitadelMemoryCache(10, clock);
            var error = assertThrows(ZitadelAuthException.class, () -> set(serving(), shared).keys(null), body);
            assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code());
            assertNull(shared.get(CACHE_KEY));
        }
    }

    @Test
    void readsTheServerWhenTheCacheHoldsNoUsableKey() {
        for (String body : unusable()) {
            var shared = new ZitadelMemoryCache(10, clock);
            shared.put(CACHE_KEY, body, 60);
            calls.set(0);
            assertTrue(has(set(serving(), shared).keys("k1"), "k1"), body);
            assertEquals(1, calls.get());
        }
    }

    @Test
    void usesKeysFor24HoursAfterTheirFetch() {
        var down = new java.util.concurrent.atomic.AtomicBoolean();
        ZitadelHttpClient http = (request, timeout) -> down.get() ? ZitadelHttpResponse.of(500)
                : ZitadelHttpResponse.json(200, served.get());
        var shared = new ZitadelMemoryCache(10, clock);
        var first = set(http, shared);
        first.keys("k1");
        down.set(true);
        clock.advance(Duration.ofHours(23));
        var second = set(http, shared);
        assertTrue(has(second.keys("k1"), "k1"));
        clock.advance(Duration.ofSeconds(3599));
        assertTrue(has(first.keys("k1"), "k1"));
        clock.advance(Duration.ofSeconds(2));
        for (var held : List.of(first, second)) {
            var error = assertThrows(ZitadelAuthException.class, () -> held.keys("k1"));
            assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code());
        }
    }

    @Test
    void keySetUnavailable() {
        var set = set((request, timeout) -> ZitadelHttpResponse.of(500), new ZitadelMemoryCache(10, clock));
        var error = assertThrows(ZitadelAuthException.class, () -> set.keys("k"));
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code());
    }

    @Test
    void fixedKeySet() {
        var key = new ZitadelPublicKey(TestKeys.signer().publicKey().jwk(), "ES256", ZitadelKeyId.of("a"));
        var jwt = new ZitadelJwt();
        var signer = TestKeys.signer();
        var token = jwt.sign(Map.of(), signer);
        assertThrows(ZitadelAuthException.class,
                () -> jwt.verify(token, id -> List.of(key), ZitadelJwtExpectation.any().expiryOptional()));
        assertEquals("ES256", key.algorithm());
    }

    @Test
    void keySetLoad() {
        var set = set((request, timeout) -> {
            throw new IOException("refused");
        }, new ZitadelMemoryCache(10, clock));
        var error = assertThrows(ZitadelAuthException.class, () -> set.keys(null));
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code());
    }

    @Test
    void keySetFetchesARotatedKeyAfterTheSharedCache() {
        for (var first : List.of(List.of("new"), List.of("old", "new"))) {
            var shared = new ZitadelMemoryCache(10, clock);
            served.set(document("old"));
            set(serving(), shared).keys(null);
            served.set(document("new"));
            var set = set(serving(), shared);
            for (var id : first) {
                assertTrue(has(set.keys(id), id), first.toString());
            }
        }
    }

    private static final class FailingCache implements ZitadelCache {
        @Override
        public String get(String key) {
            throw new IllegalStateException("down");
        }

        @Override
        public void put(String key, String value, long lifeSeconds) {
            throw new IllegalStateException("down");
        }

        @Override
        public boolean addIfAbsent(String key, long lifeSeconds) {
            throw new IllegalStateException("down");
        }

        @Override
        public ZitadelAddOutcome addWithinLimit(String key, long lifeSeconds, ZitadelQuota quota) {
            throw new IllegalStateException("down");
        }
    }

    @Test
    void keySetLoadWithAFailingCache() {
        served.set(document("k1"));
        var set = new ZitadelKeySet("https://id.example.com/keys",
                ZitadelServices.builder().http(serving()).cache(new FailingCache()).clock(clock).build());
        assertTrue(has(set.keys("k1"), "k1"));
    }

    @Test
    void letsASecondKeySetStartWithoutARequest() {
        var shared = new ZitadelMemoryCache(10, clock);
        assertTrue(has(set(serving(), shared).keys("k1"), "k1"));
        assertTrue(has(set(serving(), shared).keys("k1"), "k1"));
        assertEquals(1, calls.get());
    }

    @Test
    void keepsTheOtherKeysWhenOneEntryIsNull() {
        var jwk = new LinkedHashMap<String, Object>(TestKeys.signer().publicKey().jwk());
        jwk.put("kid", "k1");
        jwk.put("alg", "ES256");
        served.set("{\"keys\":[null," + Json.write(jwk) + "]}");
        var keys = set(serving(), new ZitadelMemoryCache(10, clock)).keys("k1");
        assertEquals(1, keys.size());
        assertTrue(has(keys, "k1"));
    }

    @Test
    void asksAgainAtOnceWhileItHasNoKey() {
        var answers = new AtomicInteger();
        var set = set((request, timeout) -> answers.incrementAndGet() == 1 ? ZitadelHttpResponse.of(500)
                : ZitadelHttpResponse.json(200, served.get()), new ZitadelMemoryCache(10, clock));
        var error = assertThrows(ZitadelAuthException.class, () -> set.keys("k1"));
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, error.code());
        assertEquals(1, set.keys("k1").size());
    }
}
