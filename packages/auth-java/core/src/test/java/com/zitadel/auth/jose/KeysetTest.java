package com.zitadel.auth.jose;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.TestKeys;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelKeyId;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelHttp;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.port.ZitadelMemoryCache;
import com.zitadel.auth.port.ZitadelServices;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.io.IOException;
import java.time.Duration;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicReference;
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

    private ZitadelKeySet set(ZitadelHttp http, ZitadelMemoryCache cache) {
        return new ZitadelKeySet("https://id.example.com/keys",
                ZitadelServices.builder().http(http).cache(cache).clock(clock).build());
    }

    private ZitadelHttp serving() {
        return (request, timeout) -> {
            calls.incrementAndGet();
            return ZitadelHttpResponse.json(200, served.get());
        };
    }

    private static boolean has(List<ZitadelPublicKey> keys, String kid) {
        return keys.stream().anyMatch(k -> k.keyId() != null && k.keyId().value().equals(kid));
    }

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
}
