package com.zitadel.auth.proof

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.port.ZitadelAddOutcome
import com.zitadel.auth.port.ZitadelCache
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelMemoryCache
import com.zitadel.auth.port.ZitadelQuota
import java.time.Instant
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ReplayTest {
    @Test
    fun replayGuard() {
        val guard = ZitadelReplayGuard(ZitadelMemoryCache(1, ZitadelFixedClock(0)))
        assertTrue(guard.first("jti", "a", 60))
        assertFalse(guard.first("jti", "a", 60))
        val error = assertFailsWith<ZitadelAuthException> { guard.first("jti", "b", 60) }
        assertEquals(ZitadelErrorCode.STORE_UNAVAILABLE, error.code())
    }

    @Test
    fun refusesANewValueOfAnOwnerAtTheLimit() {
        val guard = ZitadelReplayGuard(ZitadelMemoryCache())
        val quota = ZitadelQuota("alice", 1)
        assertTrue(guard.first("jti", "a", 60, quota))
        val error = assertFailsWith<ZitadelAuthException> { guard.first("jti", "b", 60, quota) }
        assertEquals(ZitadelErrorCode.PROOF_LIMIT_REACHED, error.code())
        assertEquals(429, error.code().httpStatus())
        assertFalse(guard.first("jti", "a", 60, quota))
    }

    @Test
    fun failsClosedOnAnAnswerThatItDoesNotKnow() {
        val cache =
            object : ZitadelCache {
                override fun get(key: String): String? = null

                override fun put(key: String, value: String, lifeSeconds: Long) {}

                override fun addIfAbsent(key: String, lifeSeconds: Long): Boolean = true

                override fun addWithinLimit(
                    key: String,
                    lifeSeconds: Long,
                    quota: ZitadelQuota,
                ): ZitadelAddOutcome = throw IllegalStateException("no answer")
            }
        val error =
            assertFailsWith<ZitadelAuthException> {
                ZitadelReplayGuard(cache).first("jti", "a", 60, ZitadelQuota("alice", 1))
            }
        assertEquals(ZitadelErrorCode.STORE_UNAVAILABLE, error.code())
    }

    private class ZitadelFixedClock(epochSecond: Long) : ZitadelClock {
        private val current: Instant = Instant.ofEpochSecond(epochSecond)

        override fun now(): Instant = current
    }
}
