package com.zitadel.auth.client

import com.zitadel.auth.credential.ZitadelPublicCredential
import com.zitadel.auth.credential.ZitadelSignedCredential
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.identifier.ZitadelClientId
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.jose.ZitadelSigner
import com.zitadel.auth.metadata.ZitadelServerMetadata
import com.zitadel.auth.port.ZitadelClock
import java.net.URI

/**
 * A Client ID Metadata Document: the client ID is the address of this document, which the
 * application serves through its [handler]. The address must be https with a path, without a
 * fragment and without user information, and the info must have a name and a redirect address;
 * anything else is refused with a configuration error for the field `clientDocument`. With a signer
 * the platform proves itself with `private_key_jwt`, and the document lists the public key.
 */
class ZitadelClientDocument(
    private val url: URI,
    private val info: ZitadelClientInfo,
    private val signer: ZitadelSigner? = null,
    private val cacheForSeconds: Long = 3600,
) : ZitadelRegistration {
    private val body: String

    init {
        val path = url.rawPath
        if (
            url.scheme != "https" ||
                url.host == null ||
                path == null ||
                path.length < 2 ||
                url.rawFragment != null ||
                url.rawUserInfo != null ||
                info.name.isEmpty() ||
                info.redirectUrls.isEmpty() ||
                cacheForSeconds < 0
        ) {
            throw ZitadelAuthException.config("clientDocument")
        }
        val local =
            info.redirectUrls.all { one ->
                one.scheme == null || one.scheme !in HTTP_SCHEMES || Urls.isLoopback(one.host)
            }
        val fields =
            LinkedHashMap<String, Any?>(
                Json.of(
                    "client_id",
                    url.toString(),
                    "client_name",
                    info.name,
                    "redirect_uris",
                    info.redirectUrls.map { it.toString() },
                    "application_type",
                    info.applicationType ?: if (local) "native" else "web",
                    "client_uri",
                    info.clientUrl?.toString(),
                    "logo_uri",
                    info.logoUrl?.toString(),
                    "grant_types",
                    info.grantTypes ?: listOf("authorization_code", "refresh_token"),
                    "response_types",
                    info.responseTypes ?: listOf("code"),
                    "token_endpoint_auth_method",
                    if (signer == null) "none" else "private_key_jwt",
                ),
            )
        if (signer != null) {
            val key = signer.publicKey
            val jwk = LinkedHashMap<String, Any?>(key.jwk)
            jwk["alg"] = key.algorithm
            jwk["use"] = "sig"
            key.keyId?.let { jwk["kid"] = it.value }
            fields["jwks"] = mapOf("keys" to listOf(jwk))
        }
        body = Json.write(fields)
    }

    /** The document as a map, as it is served. */
    fun toMap(): Map<String, Any?> = Json.`object`(body)

    /** The handler that serves the document at the path of its address. */
    fun handler(): ZitadelClientDocumentHandler =
        ZitadelClientDocumentHandler(Urls.path(url), body, cacheForSeconds)

    /**
     * The client ID of this document with its credential, when the server supports client ID
     * metadata documents, else null. The credential is the signed one when a signer is set, else a
     * public one.
     */
    override fun client(server: ZitadelServerMetadata): ZitadelRegisteredClient? {
        if (!server.clientIdMetadataDocumentSupported) {
            return null
        }
        val clientId = ZitadelClientId.of(url.toString())
        val credential =
            if (signer == null) {
                ZitadelPublicCredential(clientId)
            } else {
                ZitadelSignedCredential(signer, clientId, ZitadelClock.SYSTEM, null)
            }
        return ZitadelRegisteredClient(clientId, credential)
    }

    private companion object {
        private val HTTP_SCHEMES = listOf("http", "https")
    }
}
