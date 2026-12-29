package com.zitadel.auth.credential

/**
 * How the application authenticates to the server. A credential adds its proof to a token request
 * and returns the new request, so the request it is given is never changed. A credential refuses a
 * request that lacks the client ID it needs, with a configuration error.
 */
interface ZitadelCredential {
    /** The request with this credential added. The given request is not changed. */
    fun authenticate(request: ZitadelTokenRequest): ZitadelTokenRequest
}
