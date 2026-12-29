package com.zitadel.auth.session

import com.zitadel.auth.identifier.ZitadelSessionId

/**
 * The records of sessions, as the application keeps them. A record holds only the sealed session,
 * so a store that is shared by servers never sees a token in clear text.
 */
interface ZitadelUserSessionStore {
    /** Adds a record. A record with an ID that is already stored replaces it. */
    fun create(record: ZitadelUserSessionRecord)

    /** The record with the ID, or null when none is stored. */
    fun read(id: ZitadelSessionId): ZitadelUserSessionRecord?

    /**
     * Replaces the record when one with its ID is stored. Returns false, and stores nothing, when
     * none is.
     */
    fun updateIfPresent(record: ZitadelUserSessionRecord): Boolean

    /** Removes the record with the ID. An ID that is not stored is ignored. */
    fun delete(id: ZitadelSessionId)
}
