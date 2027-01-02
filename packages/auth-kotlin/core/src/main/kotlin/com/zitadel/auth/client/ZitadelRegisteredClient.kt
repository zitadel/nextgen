package com.zitadel.auth.client

import com.zitadel.auth.credential.ZitadelCredential
import com.zitadel.auth.identifier.ZitadelClientId

/**
 * The client ID and credential that a registration returns. The credential may hold a secret or a
 * private key, so the text form prints only the client ID.
 */
data class ZitadelRegisteredClient(
    val clientId: ZitadelClientId,
    val credential: ZitadelCredential,
) {
    /** The client ID only, because the credential may hold a secret. */
    override fun toString(): String = "ZitadelRegisteredClient[clientId=$clientId]"
}
