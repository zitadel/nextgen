package com.zitadel.auth.grant

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.credential.ZitadelCredential
import com.zitadel.auth.credential.ZitadelIdToken
import com.zitadel.auth.credential.ZitadelRefreshToken
import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.credential.ZitadelTokenRequest
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.identifier.ZitadelClientId
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Params
import com.zitadel.auth.metadata.ZitadelServerMetadata
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelServices
import com.zitadel.auth.proof.ZitadelDPoPSender
import com.zitadel.auth.telemetry.ZitadelAttributes
import java.io.IOException
import java.net.URI
import java.time.Instant
import java.util.concurrent.ConcurrentHashMap

/**
 * The token, introspection and revocation endpoints of the server. It sends each request with the
 * credential, and with a DPoP proof when one is set, and it retries once when the server asks for a
 * nonce. A request never follows a redirect, and an answer is read with the timeout of the
 * services. An answer that is not valid is refused with the failure of its status, and no token is
 * printed.
 */
class ZitadelTokenClient
private constructor(
    private val metadata: () -> ZitadelServerMetadata,
    private val credential: ZitadelCredential?,
    val services: ZitadelServices,
    private val clientId: ZitadelClientId?,
    private val dpop: ZitadelDPoPSender?,
    private val nonces: ConcurrentHashMap<String, String>,
) {
    /**
     * A client with the metadata of the server, the credential that authenticates each request, the
     * services that send it and the client ID that the credential may need. No DPoP proof is set.
     */
    constructor(
        metadata: () -> ZitadelServerMetadata,
        credential: ZitadelCredential?,
        services: ZitadelServices,
        clientId: ZitadelClientId?,
    ) : this(metadata, credential, services, clientId, null, ConcurrentHashMap())

    /** The same client with another credential. The DPoP proof and the nonces are kept. */
    fun withCredential(next: ZitadelCredential): ZitadelTokenClient =
        ZitadelTokenClient(metadata, next, services, clientId, dpop, nonces)

    /**
     * The same client with a DPoP proof on each request. It starts with no nonces, so that a nonce
     * of the bearer client is never sent with a proof.
     */
    fun withDpop(sender: ZitadelDPoPSender): ZitadelTokenClient =
        ZitadelTokenClient(metadata, credential, services, clientId, sender, ConcurrentHashMap())

    /**
     * The tokens that the grant asks the token endpoint for, in a span of the telemetry. A server
     * refusal is kept in the span as its server error, and every failure is thrown to the caller.
     */
    fun request(grant: ZitadelGrant): ZitadelTokenSet =
        services.telemetry.observe(
            ZitadelAttributes.SPAN_TOKEN_REQUEST,
            LinkedHashMap<String, Any>(),
        ) { attributes ->
            try {
                exchange(grant, attributes)
            } catch (e: ZitadelAuthException) {
                val serverError = e.serverError()
                if (serverError != null) {
                    attributes[ZitadelAttributes.SERVER_ERROR] = serverError
                }
                throw e
            }
        }

    private fun exchange(
        grant: ZitadelGrant,
        attributes: MutableMap<String, Any>,
    ): ZitadelTokenSet {
        val server = metadata()
        val started = services.clock.now().toEpochMilli()
        val parameters = grant.parameters()
        val grantType = parameters.get("grant_type")
        if (grantType != null) {
            attributes[ZitadelAttributes.GRANT_TYPE] = grantType
        }
        val body = token(server, grant, parameters)
        val accessText = Json.text(body["access_token"])
        val wanted = if (dpop == null) "bearer" else "dpop"
        if (
            accessText == null || !body["token_type"].toString().equals(wanted, ignoreCase = true)
        ) {
            if (dpop != null) {
                throw ZitadelAuthException.standard(
                    ZitadelErrorCode.PROOF_INVALID,
                    "RFC 9449",
                    null,
                )
            }
            throw ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID)
        }
        val seconds = lifetimeSeconds(body["expires_in"])
        val refresh = Json.text(body["refresh_token"])
        val id = Json.text(body["id_token"])
        val scope = Json.text(body["scope"])
        return ZitadelTokenSet(
            ZitadelAccessToken.of(accessText),
            seconds?.let { Instant.ofEpochMilli(started + (it * 1000).toLong()) },
            refresh?.let { ZitadelRefreshToken.of(it) },
            id?.let { ZitadelIdToken.of(it) },
            scope?.split(" ")?.filter { it.isNotEmpty() }?.map { ZitadelScope.of(it) }
                ?: emptyList(),
        )
    }

    private fun lifetimeSeconds(value: Any?): Double? {
        val seconds =
            when {
                value is String && LIFETIME_TEXT.matches(value) -> value.toDouble()
                value is Number -> value.toDouble()
                else -> null
            }
        return seconds?.takeIf { Math.abs(it) <= MAX_LIFETIME_SECONDS }
    }

    private fun token(
        server: ZitadelServerMetadata,
        grant: ZitadelGrant,
        parameters: Params,
    ): Map<String, Any?> {
        val sender = dpop
        if (sender != null) {
            val algorithms = server.dpopSigningAlgValuesSupported
            if (algorithms == null || !algorithms.contains(sender.algorithm())) {
                throw ZitadelAuthException.standard(
                    ZitadelErrorCode.SERVER_REFUSED,
                    "RFC 9449",
                    null,
                )
            }
        }
        return send(server.tokenEndpoint, parameters, false) { grant.parameters() }
    }

    /**
     * The claims of the token that the introspection endpoint answers for the access token. The
     * endpoint must be in the metadata, or the server is refused.
     */
    fun introspect(token: ZitadelAccessToken): Map<String, Any?> {
        val url =
            metadata().introspectionEndpoint
                ?: throw ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED)
        val parameters = Params.of("token", token.reveal())
        return send(url, parameters, false) { parameters }
    }

    /**
     * Cancels the token at the revocation endpoint. A refresh token is sent with its hint, and any
     * other token with the access token hint. The endpoint must be in the metadata, or the server
     * is refused, and an answer with no body is a success.
     */
    fun revoke(token: ZitadelSecret) {
        val url =
            metadata().revocationEndpoint
                ?: throw ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED)
        val hint = if (token is ZitadelRefreshToken) "refresh_token" else "access_token"
        val parameters = Params.of("token", token.reveal(), "token_type_hint", hint)
        send(url, parameters, true) { parameters }
    }

    private fun send(
        url: String,
        body: Params,
        empty: Boolean,
        again: () -> Params,
    ): Map<String, Any?> {
        val before = nonces[url]
        return try {
            attempt(url, body, empty)
        } catch (e: ZitadelAuthException) {
            val asked = "use_dpop_nonce" == e.serverError() && nonces[url] != before
            if (!asked) {
                throw e
            }
            attempt(url, again(), empty)
        }
    }

    private fun attempt(url: String, body: Params, empty: Boolean): Map<String, Any?> {
        val headers = LinkedHashMap<String, String>()
        headers["accept"] = "application/json"
        headers["content-type"] = "application/x-www-form-urlencoded"
        val source = credential ?: throw ZitadelAuthException.config("clientId")
        val request =
            source.authenticate(
                ZitadelTokenRequest(url, headers, body, metadata().issuer, clientId),
            )
        val all = LinkedHashMap<String, List<String>>()
        request.headers.forEach { (name, value) -> all[name] = listOf(value) }
        var out =
            ZitadelHttpRequest("POST", URI.create(request.url), all, null)
                .withBody(request.body.toString())
        val sender = dpop
        if (sender != null) {
            val proven = sender.prove(ZitadelHttpRequest.of("POST", request.url), null, nonces[url])
            out = out.withHeader("dpop", proven.header("dpop"))
        }
        val response =
            try {
                services.http.send(out, services.timeout)
            } catch (e: IOException) {
                throw ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, e)
            }
        val nonce = if (sender == null) null else response.header("dpop-nonce")
        if (nonce != null && nonce.isNotEmpty()) {
            nonces[url] = nonce
        }
        val parsed: Map<String, Any?>? =
            try {
                Json.`object`(response.text())
            } catch (e: IllegalArgumentException) {
                null
            }
        if (response.ok() && (parsed != null || empty)) {
            return parsed ?: emptyMap()
        }
        if (parsed != null && "consent_required" == parsed["error"]) {
            throw ZitadelAuthException.consentRequired(
                parsed["consent_url"] as? String,
                parsed["cause"] as? String,
                null,
            )
        }
        val down = response.status >= 500 || response.status == 429 || response.ok()
        throw ZitadelAuthException(
            if (down) ZitadelErrorCode.SERVER_UNAVAILABLE else ZitadelErrorCode.SERVER_REFUSED,
            null,
            null,
            null,
            parsed?.get("error") as? String,
            parsed?.get("error_description") as? String,
            null,
        )
    }

    companion object {
        private const val MAX_LIFETIME_SECONDS = 1e12
        private val LIFETIME_TEXT = Regex("\\d{1,12}")
    }
}
