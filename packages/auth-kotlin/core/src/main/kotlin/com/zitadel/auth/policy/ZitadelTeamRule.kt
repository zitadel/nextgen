package com.zitadel.auth.policy

/**
 * The team that a tool needs. [required] asks for a team of the caller, and [argument] names the
 * argument of the call whose value must be the team of the caller. Both members may be null.
 */
data class ZitadelTeamRule(val required: Boolean?, val argument: String?)
