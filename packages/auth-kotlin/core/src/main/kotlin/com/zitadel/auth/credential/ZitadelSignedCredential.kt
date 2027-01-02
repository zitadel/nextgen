package com.zitadel.auth.credential

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.identifier.ZitadelClientId
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Params
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.jose.ZitadelJwt
import com.zitadel.auth.jose.ZitadelSigner
import com.zitadel.auth.port.ZitadelClock
import java.net.URI
import java.util.UUID

/**
 * A client assertion as RFC 7523 defines it: a short-lived JWT signed with the application's key,
 * sent in place of a secret. The client ID and the audience may be null, and the request then gives
 * them. A missing client ID is a configuration error, and the given request is not changed.
 */
class ZitadelSignedCredential(
    private val signer: ZitadelSigner,
    private val clientId: ZitadelClientId?,
    private val clock: ZitadelClock,
    private val audience: String?,
) : ZitadelCredential {
    /**
     * A credential that takes the client ID and the audience from the request, with the system
     * clock.
     */
    constructor(signer: ZitadelSigner) : this(signer, null, ZitadelClock.SYSTEM, null)

    /**
     * The request with a new signed assertion in its body. The assertion expires after sixty
     * seconds and carries a unique ID. The given request is not changed.
     */
    override fun authenticate(request: ZitadelTokenRequest): ZitadelTokenRequest {
        val now = clock.now().epochSecond
        val id = clientId ?: request.clientId ?: throw ZitadelAuthException.config("clientId")
        val aud = audience ?: request.issuer ?: Urls.origin(URI.create(request.url))
        val claims =
            Json.of(
                "iss",
                id.value,
                "sub",
                id.value,
                "aud",
                aud,
                "iat",
                now,
                "exp",
                now + 60,
                "jti",
                UUID.randomUUID().toString(),
            )
        val assertion =
            ZitadelJwt().sign(claims, signer, mapOf("typ" to "client-authentication+jwt"))
        val body =
            Params(request.body)
                .set("client_id", id.value)
                .set(
                    "client_assertion_type",
                    "urn:ietf:params:oauth:client-assertion-type:jwt-bearer",
                )
                .set("client_assertion", assertion)
        return ZitadelTokenRequest(
            request.url,
            request.headers,
            body,
            request.issuer,
            request.clientId,
        )
    }
}
