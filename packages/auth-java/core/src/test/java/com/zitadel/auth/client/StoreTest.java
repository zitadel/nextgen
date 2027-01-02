package com.zitadel.auth.client;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.time.Duration;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;

class StoreTest {
    @Nested
    class MemoryTokenStore {
        @Test
        void givesAValueOnceAndNotAfterItsLife() {
            var clock = new ZitadelFixedClock(1_800_000_000L);
            var store = new ZitadelMemoryTokenStore(clock);
            store.put("a", "1", 10);
            assertEquals("1", store.take("a"));
            assertNull(store.take("a"));
            store.put("b", "2", 10);
            clock.advance(Duration.ofSeconds(10));
            assertNull(store.get("b"));
        }

        private ZitadelMemoryTokenStore filled() {
            var store = new ZitadelMemoryTokenStore();
            store.put("bob", "other", "1", 60);
            for (int i = 0; i < 100; i++) {
                store.put("ada", "k" + i, "1", 60);
            }
            return store;
        }

        @Test
        void dropsTheOldestRecordOfAUserAtTheLimitOfTheUser() {
            var store = filled();
            store.put("ada", "k100", "1", 60);
            assertNull(store.get("k0"));
            assertEquals("1", store.get("k1"));
            assertEquals("1", store.get("other"));
        }

        @Test
        void dropsNothingWhenARecordIsWrittenAgain() {
            var store = filled();
            store.put("ada", "k99", "2", 60);
            assertEquals("1", store.get("k0"));
        }

        @Test
        void freesThePlaceOfATakenRecord() {
            var store = filled();
            store.take("k50");
            store.put("ada", "k100", "1", 60);
            assertEquals("1", store.get("k0"));
        }

        @Test
        void dropsTheOldestRecordAtTheTotalLimit() {
            var store = new ZitadelMemoryTokenStore();
            for (int i = 0; i <= 100_000; i++) {
                store.put("k" + i, "1", 60);
            }
            assertNull(store.get("k0"));
            assertEquals("1", store.get("k1"));
        }
    }
}
