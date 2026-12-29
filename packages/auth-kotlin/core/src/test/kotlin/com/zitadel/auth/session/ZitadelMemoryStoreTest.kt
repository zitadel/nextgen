package com.zitadel.auth.session

import com.zitadel.auth.identifier.ZitadelServerSessionId
import com.zitadel.auth.identifier.ZitadelSessionId
import com.zitadel.auth.identifier.ZitadelUserId
import java.time.Duration
import java.time.Instant
import kotlin.test.Test
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ZitadelMemoryStoreTest {
    private val live: Instant = Instant.now().plus(Duration.ofDays(1))
    private val store = ZitadelMemoryStore()

    private fun record(
        id: String,
        user: String,
        serverSession: String? = null,
    ): ZitadelUserSessionRecord =
        ZitadelUserSessionRecord(
            ZitadelSessionId.of(id),
            ZitadelUserId.of(user),
            serverSession?.let { ZitadelServerSessionId.of(it) },
            "data",
            live,
        )

    @Test
    fun createDropsTheOldestRecordOfAUserAtTheLimit() {
        for (i in 0 until 100) {
            store.create(record("s$i", "alice"))
        }
        store.create(record("s100", "alice"))
        assertNull(store.read(ZitadelSessionId.of("s0")))
        for (i in 1..100) {
            assertNotNull(store.read(ZitadelSessionId.of("s$i")), "s$i stays")
        }
    }

    @Test
    fun createAtTheTotalLimitDropsTheOldestRecordOfTheStore() {
        for (i in 0 until 100_000) {
            store.create(record("s$i", "user$i"))
        }
        store.create(record("extra", "someone"))
        assertNull(store.read(ZitadelSessionId.of("s0")))
        assertNotNull(store.read(ZitadelSessionId.of("s99999")))
        assertNotNull(store.read(ZitadelSessionId.of("extra")))
    }

    @Test
    fun anUpdateKeepsTheRecordsOfTheUserAtTheLimitExact() {
        for (i in 0 until 100) {
            store.create(record("s$i", "alice"))
        }
        assertTrue(store.updateIfPresent(record("s50", "alice")))
        store.create(record("s100", "alice"))
        assertNull(store.read(ZitadelSessionId.of("s0")))
        assertNotNull(store.read(ZitadelSessionId.of("s50")))
    }

    @Test
    fun aDeletedRecordDoesNotCountTowardTheLimit() {
        for (i in 0 until 100) {
            store.create(record("s$i", "alice"))
        }
        store.delete(ZitadelSessionId.of("s0"))
        store.create(record("s100", "alice"))
        assertNotNull(store.read(ZitadelSessionId.of("s1")))
        assertNotNull(store.read(ZitadelSessionId.of("s100")))
    }

    @Test
    fun deleteByUserEmptiesTheUsersRecordsOnly() {
        store.create(record("a1", "alice"))
        store.create(record("a2", "alice"))
        store.create(record("b1", "bob"))
        store.deleteByUser(ZitadelUserId.of("alice"))
        assertNull(store.read(ZitadelSessionId.of("a1")))
        assertNull(store.read(ZitadelSessionId.of("a2")))
        assertNotNull(store.read(ZitadelSessionId.of("b1")))
    }

    @Test
    fun deleteByServerSessionRemovesOnlyItsRecords() {
        store.create(record("x1", "alice", "server-1"))
        store.create(record("x2", "alice", "server-2"))
        store.deleteByServerSession(ZitadelServerSessionId.of("server-1"))
        assertNull(store.read(ZitadelSessionId.of("x1")))
        assertNotNull(store.read(ZitadelSessionId.of("x2")))
    }
}
