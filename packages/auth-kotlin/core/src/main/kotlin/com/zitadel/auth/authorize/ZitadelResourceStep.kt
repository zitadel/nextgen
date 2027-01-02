package com.zitadel.auth.authorize

import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.internal.Params

/**
 * The login start step that names the protected resources the tokens are for, RFC 8707. Each
 * resource is added as one `resource` parameter in the order given, so a token can be issued for
 * several resources at once. An empty list adds nothing.
 */
class ZitadelResourceStep(
    val resources: List<ZitadelResourceUrl>,
) : ZitadelAuthorizeStep {
    /** The request with one `resource` parameter for each resource, in the order of the list. */
    override fun prepare(request: ZitadelAuthorizeRequest): ZitadelAuthorizeRequest {
        val next = Params(request.params)
        resources.forEach { next.add("resource", it.value) }
        return ZitadelAuthorizeRequest(next, request.state, request.nonce, request.verifier)
    }
}
