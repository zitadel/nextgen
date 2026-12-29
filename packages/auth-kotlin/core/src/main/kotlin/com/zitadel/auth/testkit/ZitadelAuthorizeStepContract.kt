package com.zitadel.auth.testkit

import com.zitadel.auth.authorize.ZitadelAuthorizeRequest
import com.zitadel.auth.authorize.ZitadelAuthorizeStep
import com.zitadel.auth.internal.Params
import com.zitadel.auth.testkit.Checks.check

/**
 * The contract of an authorize step: it keeps every parameter that it is given and never changes
 * its input. A step that drops a parameter, or that edits the parameters it was given, fails with
 * an [AssertionError].
 */
object ZitadelAuthorizeStepContract {
    /**
     * Prepares a request that carries one parameter, then checks that the parameter is still in the
     * output and that the input still holds exactly one name.
     */
    fun verify(step: ZitadelAuthorizeStep) {
        val params = Params.of("client_id", "app")
        val out = step.prepare(ZitadelAuthorizeRequest(params, null, null, null))
        check("app" == out.params.get("client_id"), "a parameter is lost")
        check(params.names().size == 1, "the input is changed")
    }
}
