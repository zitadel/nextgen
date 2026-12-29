package com.zitadel.auth.metadata

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Urls

/**
 * The metadata of the authorization server, as the library reads it from a discovery document. It
 * holds the addresses that the library calls. Every endpoint but the token endpoint may be null,
 * because a server need not publish it, and no address in it is used unless it is secure: https, or
 * http on a loopback host.
 */
data class ZitadelServerMetadata(
    val issuer: String,
    val authorizationEndpoint: String?,
    val tokenEndpoint: String,
    val keysUrl: String?,
    val introspectionEndpoint: String?,
    val revocationEndpoint: String?,
    val endSessionEndpoint: String?,
    val userinfoEndpoint: String?,
    val authorizationResponseIssParameterSupported: Boolean,
    val clientIdMetadataDocumentSupported: Boolean,
    val dpopSigningAlgValuesSupported: List<String>?,
) {
    companion object {
        /**
         * Reads a metadata document and checks its issuer, character for character. A document that
         * is not an object, or that has no secure token endpoint, is refused as `server_refused`.
         * An issuer that differs only by a trailing slash is a configuration error, and any other
         * issuer that differs is `issuer_mismatch`.
         *
         * @throws ZitadelAuthException for a document that the library refuses
         */
        fun parse(document: Any?, issuer: String): ZitadelServerMetadata {
            if (document !is Map<*, *>) {
                throw ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED)
            }
            val source = Json.map(document)
            val published = source["issuer"]
            if (issuer != published) {
                if (
                    published is String && (issuer == published + "/" || published == issuer + "/")
                ) {
                    throw ZitadelAuthException.config("issuer")
                }
                throw ZitadelAuthException(ZitadelErrorCode.ISSUER_MISMATCH)
            }
            val token =
                secure(source, "token_endpoint")
                    ?: throw ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED)
            val algorithms = source["dpop_signing_alg_values_supported"] as? List<*>
            return ZitadelServerMetadata(
                issuer = issuer,
                authorizationEndpoint = secure(source, "authorization_endpoint"),
                tokenEndpoint = token,
                keysUrl = secure(source, "jwks_uri"),
                introspectionEndpoint = secure(source, "introspection_endpoint"),
                revocationEndpoint = secure(source, "revocation_endpoint"),
                endSessionEndpoint = secure(source, "end_session_endpoint"),
                userinfoEndpoint = secure(source, "userinfo_endpoint"),
                authorizationResponseIssParameterSupported =
                    source["authorization_response_iss_parameter_supported"] == true,
                clientIdMetadataDocumentSupported =
                    source["client_id_metadata_document_supported"] == true,
                dpopSigningAlgValuesSupported = algorithms?.filterIsInstance<String>(),
            )
        }

        private fun secure(source: Map<String, Any?>, name: String): String? =
            (source[name] as? String)?.takeIf { Urls.isSecure(it) }
    }
}
