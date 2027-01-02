package com.zitadel.auth.testkit

import com.zitadel.auth.grant.ZitadelGrant
import com.zitadel.auth.testkit.Checks.check

/**
 * The contract of a grant: its parameters name a non-empty `grant_type`, and the same type on every
 * call. A grant that has no type, or whose type changes between calls, fails with an
 * [AssertionError].
 */
object ZitadelGrantContract {
    /**
     * Reads the `grant_type` of the grant twice and checks that it is set and that it does not
     * change.
     */
    fun verify(grant: ZitadelGrant) {
        val type = grant.parameters().get("grant_type")
        check(type != null && type.isNotEmpty(), "no grant_type")
        check(type == grant.parameters().get("grant_type"), "it changes")
    }
}
