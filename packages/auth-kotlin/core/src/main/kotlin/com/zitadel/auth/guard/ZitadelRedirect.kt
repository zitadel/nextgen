package com.zitadel.auth.guard

/**
 * A browser is sent to a login page. The location is the address of the login, and the cookies are
 * set on the redirect, such as the cookie that keeps the attempt of the login. The cookies hold
 * sealed values, so [toString] prints only the location and the number of cookies.
 */
data class ZitadelRedirect(val location: String, val cookies: List<String>) : ZitadelGuardResult {
    /** The kind of this result, which is `redirect`. */
    override fun kind(): String = "redirect"

    /** The location and the number of cookies, without the cookies themselves. */
    override fun toString(): String = "ZitadelRedirect[$location, ${cookies.size} cookies]"
}
