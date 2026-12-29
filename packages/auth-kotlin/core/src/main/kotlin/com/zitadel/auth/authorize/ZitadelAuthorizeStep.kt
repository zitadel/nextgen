package com.zitadel.auth.authorize

/**
 * One step of the login start or of the callback. [prepare] adds the values of the step to the
 * request before the redirect, and [accept] checks the answer of the server after the redirect
 * back. A step that has nothing to add or check keeps the default of each method, which returns its
 * argument unchanged. A failed check throws a [com.zitadel.auth.failure.ZitadelAuthException].
 */
interface ZitadelAuthorizeStep {
    /**
     * The request with the values of this step added. The default returns the request unchanged.
     */
    fun prepare(request: ZitadelAuthorizeRequest): ZitadelAuthorizeRequest = request

    /**
     * The answer, if this step accepts it. The default accepts every answer unchanged. A refused
     * answer throws a [com.zitadel.auth.failure.ZitadelAuthException].
     */
    fun accept(answer: ZitadelAuthorizeAnswer): ZitadelAuthorizeAnswer = answer
}
