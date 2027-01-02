package com.zitadel.auth.guard

/**
 * What a guard decided: [ZitadelProceed], [ZitadelRedirect] or [ZitadelRefuse]. These are the only
 * answers a guard gives, so a caller of a guard handles each one and no other. The kind is the name
 * that telemetry records.
 */
sealed interface ZitadelGuardResult {
    /** The name of this kind of result: `proceed`, `redirect` or `refuse`. */
    fun kind(): String
}
