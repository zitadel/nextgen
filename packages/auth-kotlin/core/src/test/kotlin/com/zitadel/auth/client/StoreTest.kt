package com.zitadel.auth.client

import com.zitadel.auth.testkit.ZitadelFixedClock
import java.time.Duration
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import org.junit.jupiter.api.Nested

class StoreTest {
    @Nested
    inner class MemoryTokenStore {
        @Test
        fun givesAValueOnceAndNotAfterItsLife() {
            val clock = ZitadelFixedClock(1_800_000_000L)
            val store = ZitadelMemoryTokenStore(clock)
            store.put("a", "1", 10)
            assertEquals("1", store.take("a"))
            assertNull(store.take("a"))
            store.put("b", "2", 10)
            clock.advance(Duration.ofSeconds(10))
            assertNull(store.get("b"))
        }
    }
}
