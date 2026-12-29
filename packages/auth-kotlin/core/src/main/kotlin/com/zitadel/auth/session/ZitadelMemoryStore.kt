package com.zitadel.auth.session

import com.zitadel.auth.identifier.ZitadelServerSessionId
import com.zitadel.auth.identifier.ZitadelSessionId
import com.zitadel.auth.identifier.ZitadelUserId
import java.util.TreeMap

/**
 * Sessions in memory, for one process. The records are lost when the process ends, and they are not
 * shared with other processes, so a server that runs in several processes needs a shared store. It
 * implements the session index, so that a logout can end the sessions of a user or of a server
 * session.
 *
 * The store keeps at most 100 records per user and 100000 in total. When a limit is reached on
 * create, the oldest record is dropped: first the oldest of the user, then the oldest of the store.
 * Every index holds exactly the live records, also after an update or a delete.
 */
class ZitadelMemoryStore : ZitadelUserSessionStore, ZitadelSessionIndex {
    private val records = HashMap<ZitadelSessionId, Held>()
    private val byUser = HashMap<ZitadelUserId, TreeMap<Long, Held>>()
    private val byOrder = TreeMap<Long, Held>()
    private var sequence = 0L

    /**
     * Stores the record. A record with the same id is replaced. Past the per-user or the total
     * limit the oldest records are dropped first, so the store never holds more than the limits
     * allow.
     */
    @Synchronized
    override fun create(record: ZitadelUserSessionRecord) {
        records[record.id]?.let { drop(it) }
        val user = record.userId
        while (countOf(user) >= MAX_PER_USER) {
            drop(checkNotNull(byUser[user]).firstEntry().value)
        }
        while (records.size >= MAX_TOTAL) {
            drop(checkNotNull(byOrder.firstEntry()).value)
        }
        sequence += 1
        put(Held(record, sequence))
    }

    /** The record with the id, or null when it is not in the store or has been dropped. */
    @Synchronized
    override fun read(id: ZitadelSessionId): ZitadelUserSessionRecord? = records[id]?.record

    /**
     * Replaces the record when it is in the store, keeping its place in the order, and reports
     * whether it was present.
     */
    @Synchronized
    override fun updateIfPresent(record: ZitadelUserSessionRecord): Boolean {
        val held = records[record.id] ?: return false
        drop(held)
        put(Held(record, held.sequence))
        return true
    }

    /** Removes the record with the id, if it is in the store. */
    @Synchronized
    override fun delete(id: ZitadelSessionId) {
        records[id]?.let { drop(it) }
    }

    /** Removes every record of the user. */
    @Synchronized
    override fun deleteByUser(id: ZitadelUserId) {
        val owned = byUser[id]?.values?.toList().orEmpty()
        owned.forEach { drop(it) }
    }

    /** Removes every record that belongs to the server session. */
    @Synchronized
    override fun deleteByServerSession(id: ZitadelServerSessionId) {
        val matching = records.values.filter { it.record.serverSessionId == id }
        matching.forEach { drop(it) }
    }

    private fun put(held: Held) {
        records[held.record.id] = held
        byOrder[held.sequence] = held
        byUser.getOrPut(held.record.userId) { TreeMap() }[held.sequence] = held
    }

    private fun drop(held: Held) {
        val user = held.record.userId
        records.remove(held.record.id)
        byOrder.remove(held.sequence)
        val owned = byUser[user]
        owned?.remove(held.sequence)
        if (owned != null && owned.isEmpty()) {
            byUser.remove(user)
        }
    }

    private fun countOf(user: ZitadelUserId): Int = byUser[user]?.size ?: 0

    private class Held(val record: ZitadelUserSessionRecord, val sequence: Long)

    private companion object {
        const val MAX_PER_USER = 100
        const val MAX_TOTAL = 100_000
    }
}
