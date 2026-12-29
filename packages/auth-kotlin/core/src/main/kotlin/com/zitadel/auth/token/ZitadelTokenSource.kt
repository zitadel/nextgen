package com.zitadel.auth.token

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.proof.ZitadelProofSender

/**
 * Gives the access token for outgoing calls. A source may fetch the token again when it expires or
 * is revoked, and a source that cannot give one throws the library's failure, never a null.
 */
fun interface ZitadelTokenSource {
    /**
     * The access token for the next call. It may wait for the server, and it never returns null.
     */
    fun token(): ZitadelAccessToken

    /** The proof that goes with the token, or null when the call needs none. */
    fun proof(): ZitadelProofSender? = null
}
