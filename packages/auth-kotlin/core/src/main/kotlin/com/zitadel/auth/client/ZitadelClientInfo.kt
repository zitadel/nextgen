package com.zitadel.auth.client

import java.net.URI

/**
 * What a platform says about itself to a login server. Only [name] and [redirectUrls] are required;
 * the other members may be null, and then the default of the document applies: the application type
 * is native when every redirect address is local, and the grant types and response types are the
 * usual ones.
 */
data class ZitadelClientInfo(
    val name: String,
    val redirectUrls: List<URI>,
    val applicationType: String?,
    val clientUrl: URI?,
    val logoUrl: URI?,
    val grantTypes: List<String>?,
    val responseTypes: List<String>?,
) {
    /**
     * The info with the name and the redirect addresses, and every other member left to its
     * default.
     */
    constructor(
        name: String,
        vararg redirectUrls: URI,
    ) : this(name, redirectUrls.toList(), null, null, null, null, null)
}
