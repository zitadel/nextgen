package com.zitadel.auth.credential

import com.zitadel.auth.identifier.ZitadelClientId
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Params
import java.util.Base64
import java.util.LinkedHashMap

/**
 * A credential for a confidential client that holds a secret. The secret goes in the
 * `authorization` header as HTTP Basic, with the client ID and the secret form-encoded before they
 * are joined. When the placement is [Placement.BODY] it goes in the form body instead. The given
 * request is not changed.
 */
class ZitadelSecretCredential(
    private val clientId: ZitadelClientId,
    private val secret: ZitadelSecret,
    private val placement: Placement,
) : ZitadelCredential {
    /**
     * A credential that places the secret in the `authorization` header, which is the default
     * placement.
     */
    constructor(
        clientId: ZitadelClientId,
        secret: ZitadelSecret,
    ) : this(clientId, secret, Placement.HEADER)

    /** Where the secret is sent: in the `authorization` header, or in the form body. */
    enum class Placement {
        HEADER,
        BODY,
    }

    /** The request with the secret added in the chosen place. The given request is not changed. */
    override fun authenticate(request: ZitadelTokenRequest): ZitadelTokenRequest {
        if (placement == Placement.BODY) {
            val body =
                Params(request.body)
                    .set("client_id", clientId.value)
                    .set("client_secret", secret.reveal())
            return ZitadelTokenRequest(
                request.url,
                request.headers,
                body,
                request.issuer,
                request.clientId,
            )
        }
        val basic =
            Base64.getEncoder()
                .encodeToString(
                    Bytes.utf8(
                        Params.encode(clientId.value) + ":" + Params.encode(secret.reveal()),
                    ),
                )
        val headers = LinkedHashMap(request.headers)
        headers["authorization"] = "Basic $basic"
        return ZitadelTokenRequest(
            request.url,
            headers,
            request.body,
            request.issuer,
            request.clientId,
        )
    }
}
