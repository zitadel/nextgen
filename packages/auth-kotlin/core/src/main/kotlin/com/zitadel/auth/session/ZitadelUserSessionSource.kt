package com.zitadel.auth.session

import com.zitadel.auth.port.ZitadelHttpRequest

/**
 * Where sessions live. [load] reads the session of a request, and [save] and [end] return the
 * `Set-Cookie` values that the response must carry. A source that keeps the session on the server
 * returns an empty list from [save].
 */
interface ZitadelUserSessionSource {
    /** The session of the request, or null when the request holds none or the session has ended. */
    fun load(request: ZitadelHttpRequest): ZitadelUserSession?

    /** Stores the session and returns the cookies that carry it to the browser. */
    fun save(session: ZitadelUserSession): List<String>

    /** Ends the session and returns the cookies that remove it from the browser. */
    fun end(session: ZitadelUserSession): List<String>
}
