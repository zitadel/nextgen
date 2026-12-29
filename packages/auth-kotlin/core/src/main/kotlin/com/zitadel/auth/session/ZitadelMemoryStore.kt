package com.zitadel.auth.session

import com.zitadel.auth.identifier.ZitadelServerSessionId
import com.zitadel.auth.identifier.ZitadelSessionId
import com.zitadel.auth.identifier.ZitadelUserId
import java.util.concurrent.ConcurrentHashMap

/**
 * Sessions in memory, for one process. The records are lost when the process ends, and they are not
 * shared with other processes, so a server that runs in several processes needs a shared store. It
 * implements the session index, so that a logout can end the sessions of a user or of a server
 * session.
 */
class ZitadelMemoryStore : ZitadelUserSessionStore, ZitadelSessionIndex {
    private val records = ConcurrentHashMap<ZitadelSessionId, ZitadelUserSessionRecord>()

    override fun create(record: ZitadelUserSessionRecord) {
        records[record.id] = record
    }

    override fun read(id: ZitadelSessionId): ZitadelUserSessionRecord? = records[id]

    override fun updateIfPresent(record: ZitadelUserSessionRecord): Boolean =
        records.replace(record.id, record) != null

    override fun delete(id: ZitadelSessionId) {
        records.remove(id)
    }

    override fun deleteByUser(id: ZitadelUserId) {
        records.values.removeIf { it.userId == id }
    }

    override fun deleteByServerSession(id: ZitadelServerSessionId) {
        records.values.removeIf { it.serverSessionId == id }
    }
}
