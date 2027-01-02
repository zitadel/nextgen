package com.zitadel.auth.credential

import com.zitadel.auth.identifier.ZitadelClientId
import com.zitadel.auth.internal.Params

/**
 * A credential for a public client, which has no secret. It only adds the client ID to the form
 * body of the request, so that the server knows which application asks.
 */
class ZitadelPublicCredential(private val clientId: ZitadelClientId) : ZitadelCredential {
    /** The request with the client ID set in its body. The given request is not changed. */
    override fun authenticate(request: ZitadelTokenRequest): ZitadelTokenRequest {
        val body = Params(request.body).set("client_id", clientId.value)
        return ZitadelTokenRequest(
            request.url,
            request.headers,
            body,
            request.issuer,
            request.clientId,
        )
    }
}
