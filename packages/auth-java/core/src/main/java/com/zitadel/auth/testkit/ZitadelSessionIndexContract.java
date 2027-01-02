package com.zitadel.auth.testkit;

import com.zitadel.auth.identifier.ZitadelServerSessionId;
import com.zitadel.auth.identifier.ZitadelUserId;
import com.zitadel.auth.session.ZitadelSessionIndex;

/** Deleting what is not there is no error. */
public final class ZitadelSessionIndexContract {
    private ZitadelSessionIndexContract() {
    }

    public static void verify(ZitadelSessionIndex index) {
        index.deleteByUser(ZitadelUserId.of(Checks.unique("user")));
        index.deleteByServerSession(ZitadelServerSessionId.of(Checks.unique("session")));
    }
}
