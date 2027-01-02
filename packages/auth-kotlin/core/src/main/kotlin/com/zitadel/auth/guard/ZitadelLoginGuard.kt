package com.zitadel.auth.guard

import com.zitadel.auth.config.ZitadelSignInOptions
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Params
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.port.ZitadelHttpRequest
import java.net.URI
import java.util.TreeMap

/**
 * Lets a signed-in user through and sends the others to the login. A session that the server
 * refused, or whose renewal was refused, is treated as no session. Only a browser page load is sent
 * to the login; any other request without a session is refused with 401 and a challenge. On a
 * cross-site change from a browser the request is refused with 403, and a login that cannot start
 * is refused with the error of the login. With a login page, the user is sent to the page with the
 * address of the request as `next`.
 */
class ZitadelLoginGuard(private val parts: ZitadelGuardParts) : ZitadelGuard {
    /**
     * A login guard with its own sign-in options, which replace those of the parts for this guard
     * only. The options are refused with a configuration error for the field `signIn` when the
     * instance has no login page, since only the login page reads them.
     */
    constructor(
        parts: ZitadelGuardParts,
        signIn: ZitadelSignInOptions?,
    ) : this(
        if (signIn == null) parts else parts.withSignIn(signIn),
    ) {
        if (signIn != null && parts.loginPath == null) {
            throw ZitadelAuthException.config("signIn")
        }
    }

    internal fun parts(): ZitadelGuardParts = parts

    override fun decide(
        request: ZitadelHttpRequest,
        context: ZitadelGuardContext,
    ): ZitadelGuardResult = context.recorded(parts.telemetry, this) { evaluate(request, context) }

    private fun evaluate(
        request: ZitadelHttpRequest,
        context: ZitadelGuardContext,
    ): ZitadelGuardResult {
        try {
            val sessions = parts.sessions
            val session = if (sessions == null) null else context.open(sessions, request).session
            if (sessions == null || session == null) {
                return login(request)
            }
            session.accessToken()
            val refused = ZitadelGuards.crossSite(request, sessions, false)
            return refused
                ?: ZitadelProceed(
                    session.principal(requiredPart(parts.dialect, "dialect")),
                    session,
                )
        } catch (e: ZitadelAuthException) {
            if (
                e.code() == ZitadelErrorCode.LOGIN_REQUIRED ||
                    e.code() == ZitadelErrorCode.RENEWAL_REFUSED
            ) {
                return login(request)
            }
            return ZitadelRefuse.from(e, false)
        }
    }

    private fun login(request: ZitadelHttpRequest): ZitadelGuardResult {
        if (!ZitadelGuards.browserPage(request)) {
            return ZitadelGuards.unauthorized()
        }
        val path = parts.loginPath
        if (path != null) {
            return page(request, path)
        }
        val login = parts.login ?: return ZitadelRefuse.of(401, ZitadelErrorCode.LOGIN_REQUIRED)
        try {
            return login.start(request, ZitadelGuards.target(request), null)
        } catch (e: ZitadelAuthException) {
            return ZitadelRefuse.from(e, false)
        }
    }

    private fun page(request: ZitadelHttpRequest, path: String): ZitadelGuardResult {
        val signIn = parts.signIn ?: ZitadelSignInOptions.none()
        try {
            signIn.check()
        } catch (e: ZitadelAuthException) {
            return ZitadelRefuse.of(
                500,
                ZitadelErrorCode.CONFIG_INVALID,
                emptyList(),
                emptyMap(),
                false,
                e,
            )
        }
        val location = loginPageUrl(path, request.url, signIn)
        if (ZitadelGuards.samePath(URI.create(location).path, request.url.path)) {
            return ZitadelGuards.loop("loginPath")
        }
        return ZitadelRedirect(location, emptyList())
    }

    companion object {
        /**
         * The address of the login page, relative to the site. The address of the request, without
         * its `next` query parameter, is written as `next` with its slashes collapsed, so that it
         * is never read as another host. The sign-in options add their account name, flow purpose
         * and team to the query, and a query of the login path keeps its own parameters.
         */
        fun loginPageUrl(
            loginPath: String,
            requestUrl: URI,
            signIn: ZitadelSignInOptions?,
        ): String {
            val next = Params.parse(requestUrl.rawQuery ?: "")
            val kept = Params()
            for ((name, values) in next.grouped()) {
                if (name != "next") {
                    for (value in values) {
                        kept.add(name, value)
                    }
                }
            }
            val values = TreeMap<String, String>()
            values["next"] =
                Urls.path(requestUrl).replaceFirst(Regex("^/+"), "/") +
                    (if (kept.isEmpty()) "" else "?$kept")
            put(values, "account_name", signIn?.accountName)
            put(values, "flow_purpose", signIn?.flowPurpose)
            put(values, "team_id", signIn?.teamId)
            val page = URI.create("http://site.invalid").resolve(loginPath)
            val all = Params.parse(page.rawQuery ?: "")
            for ((name, value) in values) {
                all.set(name, value)
            }
            return Urls.path(page) + "?$all" + (page.rawFragment?.let { "#$it" } ?: "")
        }

        private fun put(map: TreeMap<String, String>, name: String, value: String?) {
            if (value != null && value.isNotEmpty()) {
                map[name] = value
            }
        }
    }
}
