package com.zitadel.auth.client

import com.zitadel.auth.credential.ZitadelCredential
import com.zitadel.auth.credential.ZitadelPublicCredential
import com.zitadel.auth.identifier.ZitadelClientId
import com.zitadel.auth.identifier.ZitadelIssuer
import com.zitadel.auth.metadata.ZitadelServerMetadata

/**
 * A client ID that an administrator created for one login server. It answers only for the server
 * whose issuer is the given one, and for every other server it answers null. Without a credential
 * the client is public.
 */
class ZitadelFixedRegistration(
    private val issuer: ZitadelIssuer,
    clientId: ZitadelClientId,
    credential: ZitadelCredential? = null,
) : ZitadelRegistration {
    private val registered: ZitadelRegisteredClient =
        ZitadelRegisteredClient(clientId, credential ?: ZitadelPublicCredential(clientId))

    /** The registered client when the server has the issuer of this registration, else null. */
    override fun client(server: ZitadelServerMetadata): ZitadelRegisteredClient? =
        if (server.issuer == issuer.value) registered else null
}
