package com.zitadel.auth.session

import com.zitadel.auth.identifier.ZitadelServerSessionId
import com.zitadel.auth.identifier.ZitadelSessionId
import com.zitadel.auth.identifier.ZitadelUserId
import java.time.Instant

/**
 * A stored session. [data] is the sealed record of the session, so the store never sees a token in
 * clear text. [serverSessionId] is null when the session has no server session, and [expiresAt] is
 * the time after which the store may drop the record.
 */
data class ZitadelUserSessionRecord(
    val id: ZitadelSessionId,
    val userId: ZitadelUserId,
    val serverSessionId: ZitadelServerSessionId?,
    val data: String,
    val expiresAt: Instant,
)
