package com.zitadel.auth.middleware

import com.zitadel.auth.dialect.ZitadelDialect
import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.guard.ZitadelGuardContext
import com.zitadel.auth.guard.ZitadelGuards
import com.zitadel.auth.guard.ZitadelRefuse
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.proxy.ZitadelHostedProxy
import com.zitadel.auth.session.ZitadelSessions
import com.zitadel.auth.session.ZitadelUserSession
import java.util.concurrent.CancellationException

/**
 * Opens the session of every request, and refuses nobody who is signed out. The request is decided
 * by its Bearer or DPoP token when it carries one, which the sessions handle, so the session cookie
 * is then ignored. A hosted application answers its own paths without a session, and a session that
 * cannot be read is refused with the status of its failure, except when the hosted server is
 * unavailable or a renewal is refused. [dialect] may be null, in which case no principal is read
 * from the session.
 */
class ZitadelSessionMiddleware(
    private val sessions: ZitadelSessions,
    private val dialect: ZitadelDialect?,
) {
    /**
     * What happens with a request. When [response] is set, the request is answered with it.
     * Otherwise the handler runs with the [principal], the [session] and the [context], and it adds
     * the [cookies] with [withSessionCookies]. The text form names the class only, because the
     * cookies carry session tokens.
     */
    class Opened(
        val response: ZitadelHttpResponse?,
        val principal: ZitadelPrincipal?,
        val session: ZitadelUserSession?,
        val context: ZitadelGuardContext,
        val cookies: List<String>,
    ) {
        override fun toString(): String = "ZitadelSessionMiddleware.Opened"
    }

    /**
     * Opens the session of the request. A session that cannot be read is refused with its status,
     * except that a hosted application whose server is unavailable, or a refused renewal, lets the
     * request through. A session whose access token cannot be used names no principal, and a
     * try-again failure of that token answers 503 with a retry after five seconds.
     */
    fun open(request: ZitadelHttpRequest): Opened {
        val context = ZitadelGuardContext()
        val hosted = sessions.hosted() != null
        if (hosted && ownRoute(request.url.path.orEmpty())) {
            return Opened(null, null, null, context, emptyList())
        }
        if (ZitadelGuards.crossSite(request, sessions, false) != null) {
            return Opened(null, null, null, context, emptyList())
        }
        var found: ZitadelUserSession? = null
        try {
            found = context.open(sessions, request).session
        } catch (e: ZitadelAuthException) {
            val open = hosted && e.code() == ZitadelErrorCode.SERVER_UNAVAILABLE
            if (!open && e.code() != ZitadelErrorCode.RENEWAL_REFUSED) {
                val refused = ZitadelRefuse.from(e, false).toResponse()
                return Opened(refused, null, null, context, emptyList())
            }
        }
        val session: ZitadelUserSession? = found
        var usable = true
        if (session != null) {
            try {
                session.accessToken()
            } catch (e: ZitadelAuthException) {
                usable = false
                if (e.code() == ZitadelErrorCode.TRY_AGAIN) {
                    val response = ZitadelHttpResponse.of(503).withHeader("retry-after", "5")
                    val answer = withSessionCookies(response, context.cookies(request))
                    return Opened(answer, null, null, context, emptyList())
                }
            }
        }
        val principal: ZitadelPrincipal? =
            try {
                if (!usable || dialect == null || session == null) null
                else session.principal(dialect)
            } catch (e: CancellationException) {
                throw e
            } catch (e: RuntimeException) {
                null
            }
        context.claim(principal, session)
        return Opened(null, principal, session, context, context.cookies(request))
    }

    /**
     * Opens the session of a request that already has the record of an earlier guard or session. It
     * answers 403 for another caller than the one that the earlier record names, and the cookies of
     * the session go with it.
     */
    fun open(request: ZitadelHttpRequest, earlier: ZitadelGuardContext): Opened {
        val found = open(request)
        if (found.response != null) {
            return found
        }
        if (!earlier.claim(found.principal, found.session)) {
            val refused = withSessionCookies(ZitadelHttpResponse.of(403), found.cookies)
            return Opened(refused, null, null, earlier, emptyList())
        }
        return Opened(null, found.principal, found.session, earlier, found.cookies)
    }

    companion object {
        /**
         * The answer of the handler with the cookies of the session, which are never cached. A
         * cookie that the handler sets itself, under the same name, wins over the session cookie.
         * With no cookies the answer is returned as it is.
         */
        fun withSessionCookies(
            response: ZitadelHttpResponse,
            cookies: List<String>,
        ): ZitadelHttpResponse {
            if (cookies.isEmpty()) {
                return response
            }
            var out = response
            val present = response.headerValues("set-cookie").map { cookieName(it) }.toSet()
            for (cookie in cookies) {
                if (!present.contains(cookieName(cookie))) {
                    out = out.addHeader("set-cookie", cookie)
                }
            }
            return out.withHeader("cache-control", "private, no-store")
        }

        private fun cookieName(cookie: String): String =
            cookie.split("=", limit = 2)[0].trim { Character.isWhitespace(it) }

        private fun ownRoute(path: String): Boolean =
            path.startsWith(ZitadelHostedProxy.PATH + "/") ||
                path.startsWith(ZitadelHostedProxy.WELL_KNOWN) ||
                path == "/auth/logout"
    }
}
