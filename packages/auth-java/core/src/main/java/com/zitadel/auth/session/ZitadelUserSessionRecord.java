package com.zitadel.auth.session;

import com.zitadel.auth.identifier.ZitadelServerSessionId;
import com.zitadel.auth.identifier.ZitadelSessionId;
import com.zitadel.auth.identifier.ZitadelUserId;
import java.time.Instant;

/** A stored session. {@code data} is sealed. {@code serverSessionId} may be null. */
public record ZitadelUserSessionRecord(ZitadelSessionId id, ZitadelUserId userId,
        ZitadelServerSessionId serverSessionId, String data, Instant expiresAt) {
}
