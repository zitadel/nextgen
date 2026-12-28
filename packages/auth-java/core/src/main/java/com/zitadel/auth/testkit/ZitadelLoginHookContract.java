package com.zitadel.auth.testkit;

import com.zitadel.auth.login.ZitadelLoginHook;
import com.zitadel.auth.session.ZitadelUserSession;
import static com.zitadel.auth.testkit.Checks.check;

/** A hook keeps the user of the session. */
public final class ZitadelLoginHookContract {
    private ZitadelLoginHookContract() {
    }

    public static void verify(ZitadelLoginHook hook, ZitadelUserSession session) {
        ZitadelUserSession out = hook.afterLogin(session);
        check(out != null && out.userId().equals(session.userId()), "the user changes");
    }
}
