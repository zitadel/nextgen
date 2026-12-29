package com.zitadel.auth.testkit

import com.zitadel.auth.identifier.ZitadelServerSessionId
import com.zitadel.auth.identifier.ZitadelUserId
import com.zitadel.auth.session.ZitadelSessionIndex
import com.zitadel.auth.testkit.Checks.unique

/**
 * The contract of a session index: deleting what is not there is not an error. An index that fails
 * on a missing user or session fails the test with the error it raises.
 */
object ZitadelSessionIndexContract {
    /** Deletes a unique user and a unique server session, which were never stored. */
    fun verify(index: ZitadelSessionIndex) {
        index.deleteByUser(ZitadelUserId.of(unique("user")))
        index.deleteByServerSession(ZitadelServerSessionId.of(unique("session")))
    }
}
