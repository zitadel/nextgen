package com.zitadel.auth.logout

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.identifier.ZitadelServerSessionId
import com.zitadel.auth.identifier.ZitadelUserId
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Params
import com.zitadel.auth.jose.ZitadelJwt
import com.zitadel.auth.jose.ZitadelJwtExpectation
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.session.ZitadelSessionIndex
import java.util.Locale
import kotlin.math.ceil

/**
 * OpenID Connect Back-Channel Logout 1.0. It answers a POST with the `logout_token` form field. A
 * token is accepted only when its signature, times, audience and issuer check, its `typ` is `jwt`
 * or `logout+jwt` when it has one, its events hold the back-channel logout event as an object, and
 * it carries no nonce. A token that is repeated is refused, and the sessions named by its `sid` or
 * `sub` are dropped from the index. A refused message answers 400, an expired or unreadable one
 * answers 400 too, and a failure of the store answers 503 so the server sends it again.
 */
internal class ZitadelBackChannelReceiver(
    private val parts: ZitadelLogout.Parts,
    private val index: ZitadelSessionIndex,
) : ZitadelLogoutReceiver {
    /**
     * The answer to one logout message. A method other than POST answers 405, and the answer is
     * never cached.
     */
    override fun receive(request: ZitadelHttpRequest): ZitadelHttpResponse {
        if (request.method != "POST") {
            return answer(405)
        }
        return try {
            read(request)
            answer(200)
        } catch (e: ZitadelAuthException) {
            answer(if (e.temporary()) 503 else 400)
        } catch (e: RuntimeException) {
            answer(503)
        }
    }

    private fun read(request: ZitadelHttpRequest) {
        if (request.body.size > 1 shl 20) {
            throw invalid()
        }
        val token = Params.parse(request.text()).get("logout_token")
        if (token.isNullOrEmpty()) {
            throw invalid()
        }
        val metadata = parts.metadata()
        val jwt = parts.jwt ?: ZitadelJwt(null, parts.services.clock, parts.config.leeway())
        val claims =
            jwt.verify(
                token,
                parts.keys(),
                ZitadelJwtExpectation.of(metadata.issuer, parts.config.requireClientId().value),
            )
        checkType(token)
        val values = claims.values
        val sub = values["sub"] as? String
        val sid = values["sid"] as? String
        val events = (values["events"] as? Map<*, *>)?.get(EVENT) is Map<*, *>
        val jti = values["jti"] as? String
        if (
            !events ||
                values.containsKey("nonce") ||
                values["iat"] !is Number ||
                jti == null ||
                (sub == null && sid == null)
        ) {
            throw invalid()
        }
        val target =
            if (sid != null) {
                ZitadelLogoutTarget(null, ZitadelServerSessionId.of(sid))
            } else {
                ZitadelLogoutTarget(ZitadelUserId.of(sub ?: throw invalid()), null)
            }
        val mark = "zitadel:replay:logout:" + Bytes.sha256Url(metadata.issuer + "\n" + jti)
        val exp = values["exp"] as? Number
        val left =
            (exp?.toDouble() ?: 0.0) - parts.services.clock.now().toEpochMilli() / 1000.0 +
                parts.config.leeway()
        if (!parts.services.cache.addIfAbsent(mark, maxOf(ceil(left).toLong(), 1L))) {
            throw ZitadelAuthException(ZitadelErrorCode.PROOF_REPEATED)
        }
        try {
            val serverSessionId = target.serverSessionId
            val userId = target.userId
            if (serverSessionId != null) {
                index.deleteByServerSession(serverSessionId)
            } else if (userId != null) {
                index.deleteByUser(userId)
            }
        } catch (e: RuntimeException) {
            try {
                parts.services.cache.put(mark, "", 1L)
            } catch (ignored: RuntimeException) {}
            throw e
        }
    }

    /**
     * The `typ` of the token is optional. ZITADEL v4 sends `JWT`, and the standard says
     * `logout+jwt`, with or without the `application/` prefix. A `typ` of any other value is
     * refused.
     */
    private fun checkType(token: String) {
        val header =
            Json.`object`(Bytes.strictUtf8(Bytes.fromBase64Url(token.split(".", limit = 2)[0])))
        val type = header["typ"]
        val accepted =
            type is String &&
                type.lowercase(Locale.ROOT).replaceFirst(APPLICATION, "").matches(TYPES)
        if (header.containsKey("typ") && !accepted) {
            throw invalid()
        }
    }

    private fun answer(status: Int): ZitadelHttpResponse =
        ZitadelHttpResponse.of(status).withHeader("cache-control", "no-store")

    private fun invalid(): ZitadelAuthException =
        ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID)

    private companion object {
        private const val EVENT = "http://schemas.openid.net/event/backchannel-logout"
        private val APPLICATION = Regex("^application/")
        private val TYPES = Regex("jwt|logout\\+jwt")
    }
}
