package com.zitadel.auth.guard

import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.session.ZitadelUserSession

/**
 * The request may go on. The principal and the session may be null, as for a visitor of a public
 * page, and the headers are added to the response of the request, such as a fresh DPoP nonce. The
 * principal and the session print nothing secret, so this class prints them as they are.
 */
data class ZitadelProceed(
    val principal: ZitadelPrincipal?,
    val session: ZitadelUserSession?,
    val headers: Map<String, String> = emptyMap(),
) : ZitadelGuardResult {
    /** The kind of this result, which is `proceed`. */
    override fun kind(): String = "proceed"

    companion object {
        /** A request that may go on with no caller and no session. */
        fun anonymous(): ZitadelProceed = ZitadelProceed(null, null)
    }
}
