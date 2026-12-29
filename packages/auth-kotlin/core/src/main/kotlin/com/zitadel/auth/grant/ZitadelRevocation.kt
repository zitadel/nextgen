package com.zitadel.auth.grant

import com.zitadel.auth.credential.ZitadelSecret

/**
 * Cancels a token at the revocation endpoint, as RFC 7009 asks. It holds only the client that sends
 * the request, so that a revoke is made with the same credential as the other requests.
 */
class ZitadelRevocation(private val client: ZitadelTokenClient) {
    /**
     * Sends the token to the revocation endpoint. A refresh token is named as such in the request.
     */
    fun revoke(token: ZitadelSecret) {
        client.revoke(token)
    }
}
