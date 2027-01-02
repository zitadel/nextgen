package com.zitadel.auth.client

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class ZitadelMemoryTokenStoreTest {
    private val store = ZitadelMemoryTokenStore()

    @Test
    fun putOwnedDropsTheOldestValueOfTheOwnerAtTheLimit() {
        for (i in 0 until 100) {
            store.putOwned("alice", "k$i", "v$i", 600)
        }
        store.putOwned("alice", "k100", "v100", 600)
        assertNull(store.get("k0"))
        assertEquals("v1", store.get("k1"))
        assertEquals("v100", store.get("k100"))
    }

    @Test
    fun putOwnedKeepsTheValuesOfOtherOwners() {
        store.putOwned("bob", "b0", "vb0", 600)
        for (i in 0 until 100) {
            store.putOwned("alice", "k$i", "v$i", 600)
        }
        store.putOwned("alice", "k100", "v100", 600)
        assertEquals("vb0", store.get("b0"))
    }

    @Test
    fun putDropsTheOldestValueOfTheStoreAtTheTotalLimit() {
        for (i in 0 until 100_000) {
            store.put("k$i", "v$i", 600)
        }
        store.put("extra", "vx", 600)
        assertNull(store.get("k0"))
        assertEquals("v99999", store.get("k99999"))
        assertEquals("vx", store.get("extra"))
    }

    @Test
    fun takeGivesOutAValueOnce() {
        store.put("once", "value", 600)
        assertEquals("value", store.take("once"))
        assertNull(store.take("once"))
    }
}
