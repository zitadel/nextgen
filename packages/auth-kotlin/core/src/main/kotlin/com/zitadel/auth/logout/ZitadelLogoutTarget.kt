package com.zitadel.auth.logout

import com.zitadel.auth.identifier.ZitadelServerSessionId
import com.zitadel.auth.identifier.ZitadelUserId

/**
 * The sessions that a logout must end. One of the two members may be null, and a logout names a
 * server session when it has one, and the user otherwise.
 */
data class ZitadelLogoutTarget(
    val userId: ZitadelUserId?,
    val serverSessionId: ZitadelServerSessionId?,
)
