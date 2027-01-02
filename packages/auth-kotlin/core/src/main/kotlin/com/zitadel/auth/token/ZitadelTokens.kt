package com.zitadel.auth.token

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.credential.ZitadelCredential
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.grant.ZitadelAssertionGrant
import com.zitadel.auth.grant.ZitadelServiceGrant
import com.zitadel.auth.grant.ZitadelTokenClient
import com.zitadel.auth.grant.ZitadelTokenRenewer
import com.zitadel.auth.grant.ZitadelTokenSet
import com.zitadel.auth.identifier.ZitadelProjectId
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.jose.ZitadelSigner
import com.zitadel.auth.jose.ZitadelThumbprint
import com.zitadel.auth.port.ZitadelServices
import com.zitadel.auth.proof.ZitadelDPoPSender
import com.zitadel.auth.proof.ZitadelProofSender
import com.zitadel.auth.session.ZitadelUserSession
import java.net.URI
import java.nio.charset.StandardCharsets
import java.util.Base64
import java.util.Collections

/**
 * The most token sources that one [ZitadelTokens] keeps. The least recently used one is dropped at
 * the limit, and a dropped source only loses the token it had in memory.
 */
private const val MAX_SOURCES = 256

/**
 * The service, assertion and resource tokens of the application. Each source is cached per its
 * scopes, resources, projects and signer, so that one token serves the callers that ask for the
 * same thing, and no two servers or issuers share one cache entry. A revoked token is removed from
 * memory and from the shared cache. The settings hold the parts of the application, and the first
 * three of them are required.
 */
class ZitadelTokens(private val parts: Settings) {
    private val renewer: ZitadelTokenRenewer =
        parts.renewer
            ?: ZitadelTokenRenewer(
                parts.client,
                parts.sealer
                    ?: ZitadelSealer(
                        listOf(ZitadelSecret.of(Bytes.base64Url(parts.services.random.bytes(32)))),
                    ),
                parts.services,
            )
    private val sources: MutableMap<String, ZitadelServiceTokenSource> =
        Collections.synchronizedMap(
            object : LinkedHashMap<String, ZitadelServiceTokenSource>(16, 0.75f, true) {
                override fun removeEldestEntry(
                    eldest: MutableMap.MutableEntry<String, ZitadelServiceTokenSource>?,
                ): Boolean = size > MAX_SOURCES
            },
        )
    private val revocations = ZitadelRevocations()

    /**
     * What the parts of the application give to the tokens. The client, the services and the client
     * ID are required, and the other parts may be null. The sealer keeps the tokens in the shared
     * cache, the renewer replaces the default one, and the proof is the DPoP proof of the
     * application. The login address and the project scopes are asked for when a resource or a
     * project needs them.
     */
    class Settings(
        val client: ZitadelTokenClient,
        val services: ZitadelServices,
        val clientId: String,
        val sealer: ZitadelSealer?,
        val renewer: ZitadelTokenRenewer?,
        val replacesAccessToken: Boolean,
        val issuer: String?,
        val proof: ZitadelProofSender?,
        val loginUrl: ((ZitadelResourceUrl) -> URI)?,
        val projectScopes: ((List<ZitadelProjectId>) -> List<ZitadelScope>)?,
    )

    private class Wanted(val scopes: List<ZitadelScope>, val resources: List<ZitadelResourceUrl>) {
        fun key(): String = scopes.joinToString(" ") + "|" + resources.joinToString(" ")
    }

    private fun proofKey(): String {
        val proof = parts.proof
        return if (proof is ZitadelDPoPSender) "\u0000dpop:" + proof.thumbprint() else ""
    }

    private fun wanted(
        scopes: List<ZitadelScope>?,
        resource: ZitadelResourceUrl?,
        projects: List<ZitadelProjectId>?,
    ): Wanted {
        val all = ArrayList<ZitadelScope>(scopes.orEmpty())
        val mapper = parts.projectScopes
        if (projects != null && projects.isNotEmpty() && mapper != null) {
            all.addAll(mapper(projects))
        }
        return Wanted(all, if (resource == null) emptyList() else listOf(resource))
    }

    /**
     * A service token for the application with the scopes, the resource and the projects that are
     * asked for. Every argument may be null. A credential other than the one of the application
     * gives a token that is never cached across servers, and the same token is then not shared with
     * the other sources.
     */
    fun service(
        scopes: List<ZitadelScope>? = null,
        resource: ZitadelResourceUrl? = null,
        projects: List<ZitadelProjectId>? = null,
        credential: ZitadelCredential? = null,
    ): ZitadelTokenSource {
        val want = wanted(scopes, resource, projects)
        val grant = ZitadelServiceGrant(want.scopes, want.resources)
        if (credential != null) {
            return sharing(
                ZitadelServiceTokenSource(
                    parts.client.withCredential(credential),
                    parts.services,
                    null,
                    grant,
                    { "" },
                    parts.proof,
                ),
            )
        }
        return sources.computeIfAbsent(want.key()) {
            sharing(
                ZitadelServiceTokenSource(
                    parts.client,
                    parts.services,
                    parts.sealer,
                    grant,
                    {
                        joinKey(
                            "${parts.issuer}\n${parts.clientId}${proofKey()}",
                            join(want.resources),
                            join(want.scopes),
                        )
                    },
                    parts.proof,
                ),
            )
        }
    }

    /** The number of token sources that are kept, for the test of their limit. */
    internal fun sourceCount(): Int = sources.size

    /**
     * A token for the user named by the subject, from a JWT bearer assertion that the signer signs.
     * The subject, the signer and the issuer are required, or a configuration error for the field
     * `assertion` is thrown. The token is cached per signer and subject, so a token of one signer
     * is never given to another.
     */
    fun assertion(
        subject: String?,
        signer: ZitadelSigner?,
        scopes: List<ZitadelScope>?,
        resource: ZitadelResourceUrl?,
        projects: List<ZitadelProjectId>?,
    ): ZitadelTokenSource {
        val issuer = parts.issuer
        if (subject == null || subject.isEmpty() || signer == null || issuer == null) {
            throw ZitadelAuthException.config("assertion")
        }
        val want = wanted(scopes, resource, projects)
        val grant =
            ZitadelAssertionGrant(signer, subject, issuer, want.scopes, parts.services.clock)
        val kid = signer.publicKey.keyId?.value ?: ""
        val identity =
            listOf(
                    "assertion:$subject",
                    kid,
                    ZitadelThumbprint.of(signer.publicKey),
                    issuer,
                    parts.clientId,
                )
                .joinToString("\n")
        return sources.computeIfAbsent(identity + "|" + want.key()) {
            sharing(
                ZitadelServiceTokenSource(
                    parts.client,
                    parts.services,
                    parts.sealer,
                    grant,
                    { joinKey(identity + proofKey(), join(want.resources), join(want.scopes)) },
                    parts.proof,
                ),
            )
        }
    }

    /**
     * The session with an access token for the resource that its login asked for. A token that is
     * still valid is kept, and an expired one is renewed with the refresh token, which the result
     * holds, so the caller must save the result. A resource that the login did not ask for is
     * refused with a configuration error for the field `resource`, and a session with no refresh
     * token needs a login. A new token that does not name the resource throws
     * [ZitadelResourceTokenException], which holds the rotated session.
     */
    fun accessTokenFor(
        session: ZitadelUserSession,
        resource: ZitadelResourceUrl,
    ): ZitadelUserSession {
        val held = session.resourceTokens()[resource]
        if (held == null && !session.requestedResources().containsKey(resource)) {
            throw ZitadelAuthException.config("resource")
        }
        val soon = parts.services.clock.now().plusSeconds(30)
        val expiry = held?.expiresAt
        if (held != null && (expiry == null || expiry.isAfter(soon))) {
            return session
        }
        if (session.tokens().refreshToken == null) {
            throw ZitadelAuthException.loginRequired(null, null)
        }
        val set =
            try {
                renewer.renew(session.tokens(), resource)
            } catch (e: ZitadelAuthException) {
                if (
                    !parts.replacesAccessToken &&
                        e.code() == ZitadelErrorCode.SERVER_REFUSED &&
                        "invalid_target" == e.serverError()
                ) {
                    throw ZitadelAuthException.loginRequired(parts.loginUrl?.invoke(resource), e)
                }
                throw e
            }
        val main = session.tokens()
        val tokens =
            ZitadelTokenSet(
                if (parts.replacesAccessToken) set.accessToken else main.accessToken,
                if (parts.replacesAccessToken) set.expiresAt else main.expiresAt,
                set.refreshToken ?: main.refreshToken,
                main.idToken,
                main.scopes,
            )
        val next = session.toBuilder().tokens(tokens).build()
        val project = session.requestedResources()[resource]
        val audience =
            if (parts.replacesAccessToken && project != null) project.value else resource.value
        if (!names(set.accessToken.reveal(), audience)) {
            throw ZitadelResourceTokenException(next)
        }
        val all = LinkedHashMap<ZitadelResourceUrl, ZitadelTokenSet>(session.resourceTokens())
        val scopes = if (set.scopes.isNotEmpty()) set.scopes else held?.scopes ?: emptyList()
        all[resource] = ZitadelTokenSet(set.accessToken, set.expiresAt, null, null, scopes)
        return next.toBuilder().resourceTokens(all).build()
    }

    /**
     * Whether the token names the audience. A token that is not a JWT, or whose payload is not
     * readable, is accepted without a check, because an opaque token names no audience to check.
     */
    private fun names(token: String, audience: String): Boolean {
        val parsed = token.split(".")
        if (parsed.size < 3) {
            return true
        }
        val aud: Any? =
            try {
                val payload =
                    String(Base64.getUrlDecoder().decode(parsed[1]), StandardCharsets.UTF_8)
                Json.`object`(payload)["aud"]
            } catch (e: IllegalArgumentException) {
                return true
            }
        return if (aud is List<*>) aud.contains(audience) else audience == aud
    }

    /**
     * The token of a user who signed in, which is the access token of the session. The proof is the
     * DPoP proof of the application, so that the token is sent with it when one is set.
     */
    fun session(session: ZitadelUserSession): ZitadelTokenSource =
        object : ZitadelTokenSource {
            override fun token(): ZitadelAccessToken = session.accessToken()

            override fun proof(): ZitadelProofSender? = parts.proof
        }

    private fun sharing(source: ZitadelServiceTokenSource): ZitadelServiceTokenSource {
        source.revocations = revocations
        return source
    }

    /**
     * Cancels the token at the server, as RFC 7009 asks. The token is then never given again by any
     * source, and it is removed from the shared cache. A failure at the server is thrown after the
     * local removal.
     */
    fun revoke(token: ZitadelSecret) {
        try {
            parts.client.revoke(token)
        } finally {
            revocations.revoke(token.reveal())
            val sealing = parts.sealer
            if (sealing != null) {
                revocations.keys.forEach { key ->
                    ZitadelRevocations.forget(parts.services, sealing, key, token.reveal())
                }
            }
        }
    }

    private fun join(values: List<Any>): String = values.joinToString(" ")

    private fun joinKey(vararg values: String): String = values.joinToString("\u0000")
}
