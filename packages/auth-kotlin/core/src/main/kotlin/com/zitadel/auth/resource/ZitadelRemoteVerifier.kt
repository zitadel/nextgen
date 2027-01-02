package com.zitadel.auth.resource

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.dialect.ZitadelDialect
import com.zitadel.auth.dialect.ZitadelExpectation
import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.dialect.ZitadelTokenVerifier
import com.zitadel.auth.dialect.ZitadelV5Dialect
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.grant.ZitadelTokenClient
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.jose.ZitadelClaims
import com.zitadel.auth.port.ZitadelServices
import kotlin.math.floor

/**
 * Verifies a token by asking the server to introspect it, for a token that is not a JWT. The answer
 * must be active, must not be a refresh token, must have an expiry that has not passed, must not be
 * valid later than a minute from now, must name the issuer and one of the audiences of the
 * expectation, and must name the token type of the expectation when it has one. A positive answer
 * is kept for [cacheForSeconds], and never longer than the token lives. Zero seconds keeps nothing,
 * and a null dialect means Nextgen (v5).
 */
class ZitadelRemoteVerifier(
    private val client: ZitadelTokenClient,
    private val cacheForSeconds: Long = 0L,
    dialect: ZitadelDialect? = null,
) : ZitadelTokenVerifier {
    private val dialect: ZitadelDialect = dialect ?: ZitadelV5Dialect()
    private val services: ZitadelServices = client.services

    /**
     * The principal of an introspected token. An inactive token, an expired one, or one that names
     * another issuer or audience throws `token_invalid`, and an expired one throws `token_expired`.
     * A value that the server cannot read, such as an expiry that is not a number, is refused as
     * `token_invalid`.
     */
    override fun verify(token: ZitadelAccessToken, want: ZitadelExpectation): ZitadelPrincipal {
        val key = "zitadel:introspection:" + Bytes.sha256Url(token.reveal())
        val cachedClaims = cached(key)
        val fresh = cachedClaims == null
        val claims: Map<String, Any?> = cachedClaims ?: client.introspect(token)
        val now = services.clock.now().toEpochMilli() / 1000.0
        if (
            claims["active"] != true ||
                claims["token_type"].toString().equals("refresh_token", ignoreCase = true)
        ) {
            throw invalid()
        }
        val wanted = want.tokenType
        if (wanted != null && !namesType(claims["token_type"], wanted)) {
            throw invalid()
        }
        val exp = claims["exp"] as? Number ?: throw invalid()
        val nbf = claims["nbf"] as? Number
        if (nbf != null && nbf.toDouble() > now + 60) {
            throw invalid()
        }
        if (exp.toDouble() <= now) {
            throw ZitadelAuthException(ZitadelErrorCode.TOKEN_EXPIRED)
        }
        if (want.issuer.value != claims["iss"]) {
            throw invalid()
        }
        val aud = claims["aud"]
        val audience: List<Any?> = if (aud is List<*>) aud else listOf(aud)
        if (want.audiences.none { audience.contains(it.value) }) {
            throw invalid()
        }
        val life = floor(minOf(cacheForSeconds.toDouble(), exp.toDouble() - now)).toLong()
        if (fresh && life >= 1) {
            try {
                services.cache.put(key, Json.write(claims), life)
            } catch (ignored: RuntimeException) {}
        }
        return dialect.principal(ZitadelClaims(claims), token)
    }

    private fun cached(key: String): Map<String, Any?>? {
        if (cacheForSeconds <= 0) {
            return null
        }
        return try {
            services.cache.get(key)?.let { Json.`object`(it) }
        } catch (ignored: RuntimeException) {
            null
        }
    }

    private fun invalid(): ZitadelAuthException =
        ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID)

    private fun namesType(held: Any?, wanted: String): Boolean =
        held is String && ZitadelLocalVerifier.name(held) == ZitadelLocalVerifier.name(wanted)
}
