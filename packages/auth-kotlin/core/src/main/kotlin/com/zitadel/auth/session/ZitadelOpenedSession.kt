package com.zitadel.auth.session

/**
 * The session of a request and the cookies to set on its response. [session] is null when the
 * request holds no session that is still valid, and [cookies] may be empty.
 */
data class ZitadelOpenedSession(val session: ZitadelUserSession?, val cookies: List<String>) {
    companion object {
        /** An opened session with no session and no cookies. */
        internal fun none(): ZitadelOpenedSession = ZitadelOpenedSession(null, emptyList())
    }
}
