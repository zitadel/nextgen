package com.zitadel.auth.proof

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.port.ZitadelHttpRequest

/**
 * Adds a proof of possession to an outgoing request. The sender keeps the method, the address and
 * the body of the request. The [token] and the [nonce] may be null, and a sender that cannot sign
 * the request throws a [com.zitadel.auth.failure.ZitadelAuthException].
 */
interface ZitadelProofSender {
    /**
     * A copy of the request with the proof added. The original request is not changed. A token,
     * when it is given, is sent with the scheme of the proof.
     */
    fun prove(
        request: ZitadelHttpRequest,
        token: ZitadelAccessToken?,
        nonce: String?,
    ): ZitadelHttpRequest
}
