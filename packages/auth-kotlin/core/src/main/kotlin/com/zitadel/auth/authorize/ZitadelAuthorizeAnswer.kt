package com.zitadel.auth.authorize

import com.zitadel.auth.internal.Params

/**
 * What the server sent back to the callback: the parameters of the redirect, the state, nonce and
 * PKCE verifier of the attempt, and the issuer the library expects. [issuerRequired] says whether
 * the server must name its issuer in the redirect. The state, nonce and verifier are secrets of the
 * login, so the answer prints only its class name.
 */
class ZitadelAuthorizeAnswer(
    val params: Params,
    val state: String?,
    val nonce: String?,
    val verifier: String?,
    val issuer: String?,
    val issuerRequired: Boolean,
) {
    /** The class name only, so that the state, nonce and verifier never reach a log. */
    override fun toString(): String = "ZitadelAuthorizeAnswer"
}
