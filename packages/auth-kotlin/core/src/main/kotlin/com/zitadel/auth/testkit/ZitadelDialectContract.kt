package com.zitadel.auth.testkit

import com.zitadel.auth.dialect.ZitadelDialect
import com.zitadel.auth.jose.ZitadelClaims
import com.zitadel.auth.testkit.Checks.check

/**
 * The contract of a dialect: it reads the subject of the claims into the principal, and it gives
 * scopes for an empty request without failing. A dialect that reads another subject fails with an
 * [AssertionError].
 */
object ZitadelDialectContract {
    /**
     * Reads claims with the subject `user-1` and checks the principal id. Then asks the dialect for
     * scopes.
     */
    fun verify(dialect: ZitadelDialect) {
        val principal =
            dialect.principal(ZitadelClaims(mapOf("sub" to "user-1", "client_id" to "app")))
        check("user-1" == principal.id.value, "the subject")
        dialect.scopes(null, null, emptyList())
    }
}
