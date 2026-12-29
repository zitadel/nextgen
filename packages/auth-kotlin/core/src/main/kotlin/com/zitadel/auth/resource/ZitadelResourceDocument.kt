package com.zitadel.auth.resource

import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.proof.ZitadelProofChecker
import java.net.URI

/**
 * The protected resource metadata of RFC 9728, which a client reads to find the authorization
 * servers of an API. The document is built once from the address of the resource, the issuers, the
 * scopes and the proof checkers, and it lists the DPoP algorithms and the bound-token requirement
 * when a DPoP checker is set. The well-known URL is derived from the origin and the path of the
 * resource, so that the path is kept. The scopes and the proofs may be null.
 */
class ZitadelResourceDocument(
    resource: ZitadelResourceUrl,
    issuers: List<String>,
    scopes: List<ZitadelScope>?,
    proofs: List<ZitadelProofChecker>?,
) {
    private val fields = LinkedHashMap<String, Any>()
    private val documentUrl: String

    init {
        val address = URI.create(resource.value)
        val path = Urls.path(address)
        documentUrl =
            Urls.origin(address) +
                "/.well-known/oauth-protected-resource" +
                (if (path == "/") "" else path)
        val dpop = ZitadelBinding.dpop(proofs ?: emptyList())
        fields["resource"] = resource.value
        fields["authorization_servers"] = issuers
        if (scopes != null && scopes.isNotEmpty()) {
            fields["scopes_supported"] = scopes.map { it.value }
        }
        fields["bearer_methods_supported"] = listOf("header")
        if (dpop != null) {
            fields["dpop_signing_alg_values_supported"] = dpop.algorithms()
            if (!dpop.allowBearer()) {
                fields["dpop_bound_access_tokens_required"] = true
            }
        }
    }

    /**
     * The URL where the metadata is published, which is the origin of the resource followed by the
     * well-known path and then the path of the resource. A resource at the root has no path after
     * the well-known part.
     */
    fun url(): String = documentUrl

    /**
     * The fields of the metadata as a read-only map, in the order that the document writes them.
     * The map is a copy, so a change of it does not change the document.
     */
    fun toMap(): Map<String, Any> = fields.toMap()

    /**
     * The HTTP answer that serves the metadata: status 200, the JSON body, and an
     * `access-control-allow-origin` header of `*`, so that a browser client can read it from
     * another origin.
     */
    fun toResponse(): ZitadelHttpResponse =
        ZitadelHttpResponse.json(200, Json.write(fields))
            .withHeader("access-control-allow-origin", "*")
}
