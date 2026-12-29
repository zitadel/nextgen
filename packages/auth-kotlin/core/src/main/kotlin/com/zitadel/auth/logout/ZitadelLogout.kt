package com.zitadel.auth.logout

import com.zitadel.auth.authorize.ZitadelAuthorizeRequest
import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.grant.ZitadelTokenClient
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Params
import com.zitadel.auth.jose.ZitadelJwt
import com.zitadel.auth.jose.ZitadelPublicKey
import com.zitadel.auth.login.ZitadelReturnTo
import com.zitadel.auth.metadata.ZitadelServerMetadata
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelServices
import com.zitadel.auth.session.ZitadelCookie
import com.zitadel.auth.session.ZitadelSessionIndex
import com.zitadel.auth.session.ZitadelSessions
import com.zitadel.auth.session.ZitadelUserSession
import java.net.URI
import java.security.MessageDigest

/**
 * Ends the session: locally, at the identity server, and when the server says so. [start] clears
 * the local session and, when the server has an end-session endpoint and an ID token is held, sends
 * the browser there with a new state. [finish] takes the browser back and checks the state against
 * the cookie that [start] set. The [backChannel] receiver takes the logout tokens that the server
 * sends, and it is only available when the configuration gives a session index. A failure to revoke
 * or to read the metadata is reported to [Parts.warn] and does not stop the logout.
 */
class ZitadelLogout(
    private val parts: Parts,
) {
    /**
     * Ends the session of the request. The result holds the address to send the browser to and the
     * cookies to set. A hosted session is ended by the hosted server. When
     * [ZitadelLogoutStartOptions.revokeTokens] is set, each refresh token and access token of the
     * session and of its resources is revoked first, and a revocation that fails is reported as a
     * warning. A request with no session is sent back at once, with no cookies.
     */
    fun start(request: ZitadelHttpRequest, options: ZitadelLogoutStartOptions): Result {
        val returnTo = options.returnTo
        val config = parts.config
        val hosted = parts.sessions.hosted()
        if (hosted != null) {
            val origin = config.redirectUrl ?: "${hosted.origin(request)}/"
            return Result(local(returnTo, origin), hosted.signOut(request))
        }
        val redirectUrl = redirectUrl()
        val back = local(returnTo, redirectUrl)
        val session: ZitadelUserSession? =
            try {
                parts.sessions.load(request)
            } catch (e: ZitadelAuthException) {
                if (e.code() != ZitadelErrorCode.RENEWAL_REFUSED) {
                    throw e
                }
                null
            }
        if (session == null) {
            return Result(back, emptyList())
        }
        if (options.revokeTokens) {
            val sets = mutableListOf(session.tokens())
            sets.addAll(session.resourceTokens().values)
            for (set in sets) {
                set.refreshToken?.let { revoke(ZitadelSecret.of(it.reveal())) }
                revoke(ZitadelSecret.of(set.accessToken.reveal()))
            }
        }
        val cookies = ArrayList(parts.sessions.end(session))
        val metadata: ZitadelServerMetadata? =
            try {
                parts.metadata()
            } catch (e: RuntimeException) {
                warn(e)
                null
            }
        val endpoint = metadata?.endSessionEndpoint
        val idToken = session.tokens().idToken
        if (endpoint == null || idToken == null) {
            return Result(back, cookies)
        }
        val secure = redirectUrl.startsWith("https:")
        val state = ZitadelAuthorizeRequest.random(parts.services.random)
        val sealed = sealer().seal("logout", state + "\n" + back)
        cookies.add(ZitadelCookie.set(ZitadelCookie.name(STATE, secure), sealed, 600L, secure))
        val params = Params()
        params.add("client_id", config.requireClientId().value)
        params.add("id_token_hint", idToken.reveal())
        params.add(
            "post_logout_redirect_uri",
            URI.create(redirectUrl).resolve("logout/callback").toString(),
        )
        params.add("state", state)
        return Result(endpoint + (if (endpoint.contains("?")) "&" else "?") + params, cookies)
    }

    private fun revoke(token: ZitadelSecret) {
        try {
            parts.tokenClient.revoke(token)
        } catch (e: RuntimeException) {
            warn(e)
        }
    }

    /**
     * Completes a logout from the server's redirect. The state of the redirect must equal the state
     * that [start] sealed in the cookie, compared in constant time, or the callback is refused with
     * `callback_invalid`. The result returns to the path that was sealed with the state, which is
     * kept only when it stays on this site, and clears the state cookie.
     */
    fun finish(request: ZitadelHttpRequest): Result {
        val redirectUrl = redirectUrl()
        val secure = redirectUrl.startsWith("https:")
        val name = ZitadelCookie.name(STATE, secure)
        val stored = request.cookie(name)
        val plain = if (stored == null) null else sealer().open("logout", stored)
        val found: List<String> = plain?.split("\n") ?: listOf("")
        val state = Params.parse(request.url.rawQuery).get("state")
        val expected = found[0]
        if (
            expected.isEmpty() ||
                state == null ||
                !MessageDigest.isEqual(Bytes.utf8(expected), Bytes.utf8(state))
        ) {
            throw ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID)
        }
        val back = if (found.size > 1) found[1] else ""
        return Result(local(back, redirectUrl), listOf(ZitadelCookie.set(name, "", 0L, secure)))
    }

    /**
     * The receiver of the back-channel logout tokens that the server sends. It is refused with a
     * configuration error when the configuration gives no session index, because a logout cannot
     * end sessions it cannot find.
     */
    fun backChannel(): ZitadelLogoutReceiver {
        val index = parts.index ?: throw ZitadelAuthException.config("sessionSource")
        return ZitadelBackChannelReceiver(parts, index)
    }

    private fun local(value: String?, redirectUrl: String): String {
        val path = ZitadelReturnTo.resolve(value, redirectUrl, fallback())
        return if (path.startsWith("/") && !path.startsWith("//") && !path.startsWith("/\\")) path
        else fallback()
    }

    private fun warn(error: Throwable) {
        parts.warn?.invoke(error)
    }

    private fun fallback(): String = parts.config.defaultReturnTo ?: "/"

    private fun sealer(): ZitadelSealer =
        parts.sealer ?: throw ZitadelAuthException.config("secrets")

    private fun redirectUrl(): String =
        parts.config.redirectUrl ?: throw ZitadelAuthException.config("redirectUrl")

    /**
     * What logout uses. The sealer, the session index, the JWT verifier and the warning function
     * may be null. [metadata] and [keys] are asked on each use. A logout without a sealer fails
     * with a configuration error for `secrets` when it needs one.
     */
    class Parts(
        val config: ZitadelAuthConfig,
        val services: ZitadelServices,
        val metadata: () -> ZitadelServerMetadata,
        val keys: () -> (String?) -> List<ZitadelPublicKey>,
        val jwt: ZitadelJwt?,
        val sessions: ZitadelSessions,
        val sealer: ZitadelSealer?,
        val tokenClient: ZitadelTokenClient,
        val index: ZitadelSessionIndex?,
        val warn: ((Throwable) -> Unit)?,
    )

    /** A redirect and the cookies to set on the response. */
    data class Result(
        val location: String,
        val cookies: List<String>,
    )

    private companion object {
        private const val STATE = "zitadel-logout"
    }
}
