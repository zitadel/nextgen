package com.zitadel.auth.logout;

import com.zitadel.auth.identifier.ZitadelServerSessionId;
import com.zitadel.auth.identifier.ZitadelUserId;

/** The sessions that must end. One of the two may be null. */
public record ZitadelLogoutTarget(ZitadelUserId userId, ZitadelServerSessionId serverSessionId) {
}
