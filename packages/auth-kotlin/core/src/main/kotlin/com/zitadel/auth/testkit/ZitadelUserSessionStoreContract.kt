package com.zitadel.auth.testkit

import com.zitadel.auth.identifier.ZitadelSessionId
import com.zitadel.auth.identifier.ZitadelUserId
import com.zitadel.auth.session.ZitadelUserSessionRecord
import com.zitadel.auth.session.ZitadelUserSessionStore
import com.zitadel.auth.testkit.Checks.check
import com.zitadel.auth.testkit.Checks.unique
import java.time.Instant

/**
 * The contract of a session store: every store passes it. An update never creates a record, a
 * created record is read back, an update of a present record succeeds, and a deleted record stays
 * deleted. A broken store fails with an [AssertionError].
 */
object ZitadelUserSessionStoreContract {
    /** Runs the create, read, update and delete steps of one record and checks each answer. */
    fun verify(store: ZitadelUserSessionStore) {
        val id = ZitadelSessionId.of(unique("session"))
        val record =
            ZitadelUserSessionRecord(
                id,
                ZitadelUserId.of("user-1"),
                null,
                "data",
                Instant.now().plusSeconds(60),
            )
        check(store.read(id) == null, "a missing record")
        check(!store.updateIfPresent(record), "an update makes a record")
        check(store.read(id) == null, "an update makes a record")
        store.create(record)
        check(store.read(id)?.data == "data", "the record is lost")
        check(store.updateIfPresent(record), "an update is refused")
        store.delete(id)
        check(store.read(id) == null, "the record stays")
        check(!store.updateIfPresent(record), "a deleted record comes back")
    }
}
