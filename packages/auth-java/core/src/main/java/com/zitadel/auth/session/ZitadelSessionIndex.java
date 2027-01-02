package com.zitadel.auth.session;

import com.zitadel.auth.identifier.ZitadelServerSessionId;
import com.zitadel.auth.identifier.ZitadelUserId;

/** A store that can end sessions for back-channel logout. */
public interface ZitadelSessionIndex {
    void deleteByUser(ZitadelUserId id);

    void deleteByServerSession(ZitadelServerSessionId id);
}
