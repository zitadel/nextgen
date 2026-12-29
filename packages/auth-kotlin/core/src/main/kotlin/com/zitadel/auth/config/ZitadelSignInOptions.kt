package com.zitadel.auth.config

import com.zitadel.auth.failure.ZitadelAuthException

/**
 * The extra values for the login page of the hosted mode. Each value may be null. The [check]
 * refuses a purpose that is not on the closed list, an account name over 254 code points, or a team
 * ID over 128 code points, and any control character or bidirectional control character in the last
 * two.
 */
data class ZitadelSignInOptions(
    val accountName: String?,
    val flowPurpose: String?,
    val teamId: String?,
) {

    /** A copy of these options with the given team ID. */
    fun withTeam(team: String?): ZitadelSignInOptions =
        ZitadelSignInOptions(accountName, flowPurpose, team)

    /**
     * Checks the values. A value that breaks a rule is refused with a configuration error for its
     * field.
     */
    fun check() {
        if (!flowPurpose.isNullOrEmpty() && flowPurpose !in PURPOSES) {
            throw ZitadelAuthException.config("flowPurpose")
        }
        if (!plain(accountName, 254)) {
            throw ZitadelAuthException.config("accountName")
        }
        if (!plain(teamId, 128)) {
            throw ZitadelAuthException.config("teamId")
        }
    }

    companion object {
        private val PURPOSES: List<String> =
            listOf("login", "register", "recovery", "profiling", "reauth", "link_account")

        /** The options with no value set. */
        fun none(): ZitadelSignInOptions = ZitadelSignInOptions(null, null, null)

        private fun plain(value: String?, limit: Int): Boolean =
            value == null ||
                (value.codePointCount(0, value.length) <= limit &&
                    value.codePoints().noneMatch { c ->
                        Character.isISOControl(c) ||
                            c == 0x061C ||
                            c == 0x200E ||
                            c == 0x200F ||
                            c in 0x202A..0x202E ||
                            c in 0x2066..0x2069
                    })
    }
}
