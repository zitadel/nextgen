package com.zitadel.auth.testkit

import com.zitadel.auth.login.ZitadelLoginHook
import com.zitadel.auth.session.ZitadelUserSession
import com.zitadel.auth.testkit.Checks.check

/**
 * The contract of a login hook: after a login it returns a session for the same user. A hook that
 * returns no session, or one for another user, fails with an [AssertionError].
 */
object ZitadelLoginHookContract {
    /**
     * Passes the session through the hook and checks that the answer is a session of the same user.
     */
    fun verify(hook: ZitadelLoginHook, session: ZitadelUserSession) {
        val out = hook.afterLogin(session)
        check(out != null && out.userId() == session.userId(), "the user changes")
    }
}
