package com.zitadel.auth.grant

import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.internal.Params

/**
 * The client credentials grant, which gives a token for the application itself. Without scopes and
 * resources it asks for the default token of the application.
 */
class ZitadelServiceGrant(
    val scopes: List<ZitadelScope> = emptyList(),
    val resources: List<ZitadelResourceUrl> = emptyList(),
) : ZitadelGrant {
    /** The form of the grant with the scopes and the resources that were asked for. */
    override fun parameters(): Params =
        ZitadelGrant.params(scopes, resources, "grant_type", "client_credentials")
}
