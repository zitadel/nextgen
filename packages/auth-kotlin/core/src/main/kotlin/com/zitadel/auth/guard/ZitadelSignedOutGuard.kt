package com.zitadel.auth.guard

import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Params
import com.zitadel.auth.port.ZitadelHttpRequest
import java.net.URI

/**
 * For pages such as the sign-in page: a signed-in user is sent away to the local path that the
 * guard names. A page of an unfinished flow, such as a profiling, re-authentication, account link
 * or auth request, lets the signed-in user stay, and a visitor without a session passes with no
 * caller. The redirect path must be local and must not be the page itself, which is refused with a
 * configuration error so that the page never loops.
 */
class ZitadelSignedOutGuard(private val parts: ZitadelGuardParts, private val redirectTo: String) :
    ZitadelGuard {
    init {
        if (!ZitadelAuthConfig.localPath(redirectTo)) {
            throw ZitadelAuthException.config("redirectTo")
        }
        if (parts.sessions == null) {
            throw ZitadelAuthException.config("sessionSource")
        }
    }

    override fun decide(
        request: ZitadelHttpRequest,
        context: ZitadelGuardContext,
    ): ZitadelGuardResult = context.recorded(parts.telemetry, this) { evaluate(request, context) }

    private fun evaluate(
        request: ZitadelHttpRequest,
        context: ZitadelGuardContext,
    ): ZitadelGuardResult {
        try {
            val sessions = requiredPart(parts.sessions, "sessionSource")
            val session =
                context.open(sessions, request).session ?: return ZitadelProceed.anonymous()
            session.accessToken()
            if (pending(request.url)) {
                return ZitadelProceed(
                    session.principal(requiredPart(parts.dialect, "dialect")),
                    session,
                )
            }
            if (ZitadelGuards.samePath(URI.create(redirectTo).path, request.url.path)) {
                return ZitadelGuards.loop("redirectTo")
            }
            return ZitadelRedirect(redirectTo, emptyList())
        } catch (e: ZitadelAuthException) {
            val hosted = parts.sessions?.hosted() != null
            val gone =
                e.code() == ZitadelErrorCode.LOGIN_REQUIRED ||
                    e.code() == ZitadelErrorCode.RENEWAL_REFUSED ||
                    (hosted && e.code() == ZitadelErrorCode.SERVER_UNAVAILABLE)
            return if (gone) ZitadelProceed.anonymous() else ZitadelRefuse.from(e, false)
        }
    }

    companion object {
        private val PENDING_PURPOSES: List<String> = listOf("profiling", "reauth", "link_account")

        private fun pending(url: URI): Boolean {
            val query = Params.parse(url.rawQuery ?: "")
            val purpose = query.get("flow_purpose")
            return PENDING_PURPOSES.contains(purpose ?: "") ||
                query.get("auth_request") != null ||
                query.get("flow") != null
        }
    }
}
