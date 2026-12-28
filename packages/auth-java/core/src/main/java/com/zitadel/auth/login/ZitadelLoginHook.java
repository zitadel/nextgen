package com.zitadel.auth.login;

import com.zitadel.auth.session.ZitadelUserSession;

/** Runs after a login. It may change claims; it may not change who signed in. */
@FunctionalInterface
public interface ZitadelLoginHook {
    ZitadelUserSession afterLogin(ZitadelUserSession session);
}
