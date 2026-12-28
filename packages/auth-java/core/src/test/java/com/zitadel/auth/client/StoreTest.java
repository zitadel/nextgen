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
    }
}
