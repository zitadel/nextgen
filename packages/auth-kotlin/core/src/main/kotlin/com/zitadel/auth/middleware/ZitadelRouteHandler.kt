package com.zitadel.auth.middleware

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelTeamId
import com.zitadel.auth.internal.Params
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.login.ZitadelLogin
import com.zitadel.auth.login.ZitadelLoginStartOptions
import com.zitadel.auth.logout.ZitadelLogout
import com.zitadel.auth.logout.ZitadelLogoutReceiver
import com.zitadel.auth.logout.ZitadelLogoutStartOptions
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.proxy.ZitadelHostedProxy
import java.net.URI
import java.util.concurrent.CancellationException

/**
 * Answers the login and logout routes of the application, and the receivers of the logout of the
 * server. The routes sit under the base path of the redirect URL, or under `/auth/` when the hosted
 * proxy is used, where the proxy answers the paths of `/__nextgen`. A logout by POST is refused
 * with 403 when it comes from another site. A library error on a route answers with its status and
 * its wire code, and never with the cause. A redirect URL that is missing on a route that needs it
 * is a configuration error. Only the logout of [Parts] is required.
 */
class ZitadelRouteHandler(private val parts: Parts) {
    /**
     * The parts of the routes. Every member but [logout] may be null: a null redirect URL is
     * allowed only with the hosted proxy, and a null receiver map means that there are none.
     */
    class Parts(
        val redirectUrl: String?,
        val host: ((ZitadelHttpRequest) -> String?)?,
        val login: ZitadelLogin?,
        val logout: ZitadelLogout,
        val receivers: Map<String, ZitadelLogoutReceiver?>?,
        val proxy: ZitadelHostedProxy?,
    )

    private val receivers: Map<String, ZitadelLogoutReceiver?> = parts.receivers ?: emptyMap()

    init {
        checkReceivers(receivers)
    }

    /**
     * True if [handle] answers the path, and false when the application answers it. The check does
     * not call the handler, so it can be asked for any path.
     */
    fun handles(path: String): Boolean {
        val proxy = parts.proxy
        if (proxy != null && isHosted(path)) {
            return true
        }
        val base = base()
        if (proxy == null && path == redirectPath()) {
            return true
        }
        return path == base + "logout" ||
            (parts.login != null && path == base + "login") ||
            (proxy == null && path == base + "logout/callback") ||
            (path.startsWith(base) && receivers.containsKey(path.substring(base.length)))
    }

    /**
     * Answers the request of a route. It returns the response of the route, the response of the
     * proxy for a hosted path, or 404 for a path that no route owns. A library error answers with
     * its status and its wire code, without a cache, and any other error is thrown again.
     */
    fun handle(request: ZitadelHttpRequest): ZitadelHttpResponse {
        val proxy = parts.proxy
        val hosted = proxy != null
        val path = Urls.path(request.url)
        val base = base()
        if (proxy != null && isHosted(path)) {
            return proxy.handle(request)
        }
        val method = request.method
        val login = parts.login
        try {
            if (
                !hosted &&
                    login != null &&
                    method == "GET" &&
                    path == redirectPath() &&
                    path != base + "logout/callback"
            ) {
                val result = login.finish(request)
                return redirect(result.returnTo, result.cookies, 303)
            }
            val query = query(request)
            if (login != null && method == "GET" && path == base + "login") {
                val start =
                    ZitadelLoginStartOptions.builder()
                        .returnTo(query.get("return_to"))
                        .loginHint(query.get("login_hint"))
                val team = query.get("team")
                if (team != null && team.isNotEmpty()) {
                    start.team(ZitadelTeamId.of(team))
                }
                val resource = query.get("resource")
                if (resource != null) {
                    try {
                        start.resources(listOf(ZitadelResourceUrl.of(resource)))
                    } catch (e: CancellationException) {
                        throw e
                    } catch (e: RuntimeException) {
                        return ZitadelHttpResponse.of(400, "config_invalid")
                            .withHeader("cache-control", "no-store")
                    }
                }
                val found = login.start(request, start.build())
                return redirect(found.location, found.cookies, 302)
            }
            if (method == "POST" && path == base + "logout") {
                if (crossSite(request)) {
                    return ZitadelHttpResponse.of(403)
                }
                val returnTo = form(request).get("return_to")
                val found =
                    parts.logout.start(
                        request,
                        ZitadelLogoutStartOptions(returnTo ?: query.get("return_to"), true),
                    )
                return redirect(found.location, found.cookies, 303)
            }
            if (!hosted && method == "GET" && path == base + "logout/callback") {
                val found = parts.logout.finish(request)
                return redirect(found.location, found.cookies, 303)
            }
            for ((name, receiver) in receivers) {
                if (path == base + name && receiver != null) {
                    return receiver.receive(request)
                }
            }
            return ZitadelHttpResponse.of(404)
        } catch (e: ZitadelAuthException) {
            return ZitadelHttpResponse.of(e.httpStatus(), e.code().wire())
                .withHeader("cache-control", "no-store")
        }
    }

    private fun isHosted(path: String): Boolean =
        path.startsWith(ZitadelHostedProxy.PATH + "/") ||
            path.startsWith(ZitadelHostedProxy.WELL_KNOWN)

    private fun redirectUrl(): String =
        parts.redirectUrl ?: throw ZitadelAuthException.config("redirectUrl")

    private fun redirectPath(): String? = URI.create(redirectUrl()).rawPath

    private fun base(): String {
        if (parts.proxy != null) {
            return "/auth/"
        }
        val callback = redirectPath() ?: return "/"
        val slash = callback.lastIndexOf('/')
        return if (slash < 0) "/" else callback.substring(0, slash + 1)
    }

    private fun crossSite(request: ZitadelHttpRequest): Boolean {
        val site = request.header("sec-fetch-site")
        val origin = request.header("origin")
        if (site != null && site != "same-origin" && site != "none") {
            return true
        }
        if (origin == null) {
            return false
        }
        val redirect = parts.redirectUrl
        if (redirect != null) {
            return origin != Urls.origin(URI.create(redirect))
        }
        val from = Urls.parse(origin)
        val hostOf = parts.host
        val host: String? = if (hostOf == null) Urls.host(request.url) else hostOf(request)
        return site == null && (from == null || from.host == null || Urls.host(from) != host)
    }

    private fun form(request: ZitadelHttpRequest): Params {
        val type = request.header("content-type")
        if (
            type == null ||
                !type.startsWith("application/x-www-form-urlencoded") ||
                request.body.size > 16 * 1024
        ) {
            return Params()
        }
        return Params.parse(request.text())
    }

    private fun query(request: ZitadelHttpRequest): Params =
        Params.parse(request.url.rawQuery ?: "")

    companion object {
        private val RECEIVER_NAME = Regex("[^/{}?#][^{}?#]*")

        /**
         * Checks the names and the receivers of the logout receivers, which the library checks at
         * its start too. A name may not start with `/`, `{`, `}`, `?` or `#`, and it may not
         * contain `{`, `}`, `?` or `#`. A null receiver, or a name that does not fit, throws a
         * configuration error that names `logoutReceivers`.
         */
        fun checkReceivers(receivers: Map<String, ZitadelLogoutReceiver?>) {
            receivers.forEach { (name, receiver) ->
                if (receiver == null || !RECEIVER_NAME.matches(name)) {
                    throw ZitadelAuthException.config("logoutReceivers")
                }
            }
        }

        private fun redirect(
            location: String,
            cookies: List<String>,
            status: Int,
        ): ZitadelHttpResponse {
            var response =
                ZitadelHttpResponse.of(status)
                    .withHeader("location", location)
                    .withHeader("cache-control", "no-store")
            for (cookie in cookies) {
                response = response.addHeader("set-cookie", cookie)
            }
            return if (cookies.isEmpty()) response
            else response.withHeader("cache-control", "private, no-store")
        }
    }
}
