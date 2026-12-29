package com.zitadel.auth.login

import com.zitadel.auth.session.ZitadelUserSession

/**
 * A step that runs after a login is accepted and before its session is saved. A hook may add or
 * change the claims of the session, but it may not change who signed in: the user, the server
 * session and the tokens must stay the same. A hook that fails with any error other than
 * `login_refused` makes the login refused with `login_refused`, and the cause is kept on that
 * failure. A hook that returns null, or a session that differs in user, server session or tokens,
 * is refused with a configuration error for `loginHooks`.
 */
fun interface ZitadelLoginHook {
    /**
     * The session after this hook. It must carry the same user, server session and tokens as the
     * session that was given, and may carry changed claims.
     */
    fun afterLogin(session: ZitadelUserSession): ZitadelUserSession?
}
