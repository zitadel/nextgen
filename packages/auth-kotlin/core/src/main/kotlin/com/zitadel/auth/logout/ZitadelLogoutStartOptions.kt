package com.zitadel.auth.logout

/**
 * What a logout does. [returnTo] may be null, and then the default return path is used.
 * [revokeTokens] cancels the tokens at the server first, as RFC 7009 defines, so that a stolen
 * token stops working when the user signs out.
 */
data class ZitadelLogoutStartOptions(
    val returnTo: String?,
    val revokeTokens: Boolean,
) {
    companion object {
        /** The options of a logout with no return path and no revocation. */
        fun none(): ZitadelLogoutStartOptions = ZitadelLogoutStartOptions(null, false)
    }
}
