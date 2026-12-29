package com.zitadel.auth.session

import com.zitadel.auth.identifier.ZitadelServerSessionId
import com.zitadel.auth.identifier.ZitadelUserId

/**
 * A store that can end sessions for back-channel logout. A logout from the identity server names
 * the user or the server session, and the store drops every record that matches.
 */
interface ZitadelSessionIndex {
    /** Drops every session of the user. */
    fun deleteByUser(id: ZitadelUserId)

    /** Drops every session that belongs to the server session. */
    fun deleteByServerSession(id: ZitadelServerSessionId)
}
