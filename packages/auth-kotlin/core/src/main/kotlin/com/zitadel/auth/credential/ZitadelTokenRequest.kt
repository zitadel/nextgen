package com.zitadel.auth.credential

import com.zitadel.auth.identifier.ZitadelClientId
import com.zitadel.auth.internal.Params

/**
 * A request to the token, introspection or revocation endpoint. The [issuer] and the [clientId] may
 * be null, and a credential may then take the client ID from the request. Its string form holds
 * only the URL, so the body and the headers, which can carry a secret, never print.
 */
data class ZitadelTokenRequest(
    val url: String,
    val headers: Map<String, String>,
    val body: Params,
    val issuer: String?,
    val clientId: ZitadelClientId?,
) {
    /** The URL of the request in brackets. The body and the headers never appear here. */
    override fun toString(): String = "ZitadelTokenRequest[$url]"
}
