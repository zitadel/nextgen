package com.zitadel.auth.grant

import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.internal.Params

/**
 * The form parameters of one token request. Each grant type names its own parameters, and the
 * shared scope and resource parameters are added the same way for all of them.
 */
interface ZitadelGrant {
    /** The form parameters of the request. A grant that is not valid throws its failure. */
    fun parameters(): Params

    companion object {
        /**
         * The form with the given name and value pairs, the scopes joined by spaces without
         * repeats, and one `resource` parameter for each resource. Empty scopes add no `scope`
         * parameter. A null pair value is left out of the form.
         */
        fun params(
            scopes: List<ZitadelScope>?,
            resources: List<ZitadelResourceUrl>?,
            vararg pairs: String?,
        ): Params {
            val out = Params.of(*pairs)
            if (!scopes.isNullOrEmpty()) {
                out.set("scope", scopes.map { it.value }.distinct().joinToString(" "))
            }
            resources?.forEach { out.add("resource", it.value) }
            return out
        }
    }
}
