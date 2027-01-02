package com.zitadel.auth.login

import com.zitadel.auth.session.ZitadelUserSession

/**
 * The outcome of a login that finished: the session that was opened, the cookies to set on the
 * response, and the path to return to, which is always on this site. The session holds the tokens,
 * so the result prints only its class name.
 */
class ZitadelLoginResult(
    val session: ZitadelUserSession,
    val cookies: List<String>,
    val returnTo: String,
) {
    /** The class name only, so that the tokens of the session never reach a log. */
    override fun toString(): String = "ZitadelLoginResult"
}
