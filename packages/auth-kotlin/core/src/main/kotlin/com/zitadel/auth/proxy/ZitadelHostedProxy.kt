package com.zitadel.auth.proxy

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.session.ZitadelHostedSession
import java.io.IOException
import java.net.URI
import java.net.URLDecoder
import java.nio.charset.StandardCharsets
import java.util.Locale
import java.util.concurrent.CancellationException

/**
 * Serves the paths under `/__nextgen` on the site of the application, so that the login of the
 * hosted mode is first party. A path is forwarded only when it is one of the shared paths of the
 * project: the session, the identity provider callbacks, and the authorization server of this
 * project. Another issuer answers 404 as ZITADEL does, and a path that is not shared answers 404
 * without a call. The project secret is added only to a token exchange that is same-origin and
 * carries no `Authorization` header of its own. A body above one megabyte answers 413, and a server
 * that does not answer within the timeout or cannot be reached answers 502. The transport must not
 * follow redirects, as the [com.zitadel.auth.port.ZitadelHttp] contract requires.
 */
class ZitadelHostedProxy(
    private val hosted: ZitadelHostedSession,
    server: String?,
    app: String?,
    loginPath: String?,
    clientAddress: ((ZitadelHttpRequest) -> String?)?,
) {
    private val server: URI =
        Urls.parse(server)?.takeIf { it.scheme != null && HTTP_SCHEME.matches(it.scheme) }
            ?: throw ZitadelAuthException.config("issuer")
    private val app: URI? = app?.let { raw ->
        Urls.parse(raw)?.takeIf { it.host != null }
            ?: throw ZitadelAuthException.config("redirectUrl")
    }
    private val loginPath: String = loginPath ?: "/login"
    private val clientAddress: (ZitadelHttpRequest) -> String? = clientAddress ?: { null }

    /**
     * Forwards the request to the server, or answers it, as the proxy of the hosted mode does. The
     * answer keeps the cache rules of the cookies: an answer that sets a session cookie is never
     * cached.
     */
    fun handle(request: ZitadelHttpRequest): ZitadelHttpResponse {
        val found = allowed(request.url)
        if (found == FOREIGN) {
            return foreignIssuer()
        }
        if (found == null) {
            return ZitadelHttpResponse.of(404)
        }
        val own = hosted.cookieName(request)
        val shared = hosted.sharedCookieName(request)
        val jar = request.cookies()
        val theirs = jar[shared]
        val probes =
            request.method == "GET" && !jar.containsKey(own) && isSession(found, "/sessions/me")
        val site: URI = app ?: hosted.origin(request)
        val headers =
            ZitadelProxyHeaders(
                own,
                site,
                loginPath,
                peer(request),
                hosted.trustsForwardedHeaders(),
                if (probes) theirs else null,
            )
        val sent = headers.request(request.headers)
        if (!sent.containsKey("authorization") && needsSecret(request, found, site)) {
            sent["authorization"] = listOf("Bearer " + hosted.projectSecret().reveal())
        }
        if (request.body.size > MAX_BODY) {
            return ZitadelHttpResponse.of(413)
        }
        val query = request.url.rawQuery
        val target =
            URI.create(
                server.toString().removeSuffix("/") +
                    encodePath(found) +
                    (if (query == null) "" else "?$query"),
            )
        val response =
            send(ZitadelHttpRequest(request.method, target, sent, request.body))
                ?: return unreachable()
        if (probes && response.body.size > MAX_BODY) {
            return ZitadelHttpResponse.of(502)
        }
        val signedIn =
            response.headerValues("set-cookie").any {
                ZitadelProxyHeaders.bare(
                    it.split("=", limit = 2)[0].trim { c -> Character.isWhitespace(c) },
                ) == ZitadelProxyHeaders.SERVER_COOKIE
            }
        val out = headers.response(response, request)
        if (theirs == null || theirs.isEmpty()) {
            return out
        }
        val signsOut = request.method == "DELETE" && isSession(found, "/sessions/me")
        val signsIn =
            request.method == "POST" &&
                isSession(found, "/sessions/exchange") &&
                response.status < 300 &&
                signedIn
        var added: String? = null
        if (signsOut || signsIn) {
            if (hosted.retire(theirs, signsOut)) {
                added = hosted.cookie(request, shared, "", 0L)
            }
        } else if (probes && response.status == 200 && !signedIn) {
            added = hosted.copy(request, theirs, response.status, response.text())
        }
        return if (added == null) {
            out
        } else {
            out.addHeader("set-cookie", added).withHeader("cache-control", "private, no-store")
        }
    }

    private fun send(request: ZitadelHttpRequest): ZitadelHttpResponse? {
        return try {
            hosted.http().send(request, hosted.timeout())
        } catch (e: CancellationException) {
            throw e
        } catch (e: IOException) {
            null
        } catch (e: RuntimeException) {
            null
        }
    }

    private fun isSession(path: String, operation: String): Boolean =
        path.removePrefix("/api/v1") == "/projects/" + hosted.projectId().value + operation

    private fun needsSecret(request: ZitadelHttpRequest, path: String, site: URI): Boolean {
        if (request.method != "POST" || !isSession(path, "/sessions/exchange")) {
            return false
        }
        val fetch = request.header("sec-fetch-site")
        if (fetch != null) {
            return fetch == "same-origin"
        }
        val origin = request.header("origin")
        val from = if (origin == null) null else Urls.parse(origin)
        return origin == null ||
            (from != null &&
                from.host != null &&
                Urls.host(from)?.equals(Urls.host(site), ignoreCase = true) == true)
    }

    private fun allowed(url: URI): String? {
        val raw = Urls.path(url)
        val path = decoded(raw) ?: return null
        val clean = !ENCODED_SLASH.matches(raw) && !ESCAPED_SEGMENTS.matches(path)
        val own = "/oauth/" + hosted.projectId().value
        if (path.startsWith(WELL_KNOWN)) {
            return if (clean && path.substring(WELL_KNOWN.length) == hosted.projectId().value) {
                "/.well-known/oauth-authorization-server$own"
            } else {
                FOREIGN
            }
        }
        if (!path.startsWith("$PATH/")) {
            return null
        }
        val rest = path.substring(PATH.length)
        val head =
            if (raw.length > PATH.length) raw.substring(PATH.length + 1).split("/", limit = 2)[0]
            else ""
        val read = decoded(head)
        if (
            read != null &&
                read != head &&
                (read.equals("oauth", ignoreCase = true) ||
                    read.equals(".well-known", ignoreCase = true))
        ) {
            return FOREIGN
        }
        val issuer = rest.replaceFirst(METADATA_PREFIX, "")
        if (issuer == "/oauth" || issuer.startsWith("/oauth/")) {
            return if (clean && (issuer == own || issuer.startsWith("$own/"))) rest else FOREIGN
        }
        return if (clean && (rest.startsWith("/api/v1/") || rest.startsWith("/idp/"))) rest
        else null
    }

    private fun peer(request: ZitadelHttpRequest): String? {
        val given = clientAddress(request)
        val peer = request.peer
        return if (given != null || peer == null) {
            given
        } else {
            peer.replaceFirst(MAPPED_IPV4, "")
        }
    }

    /** The constants of the proxy: the path it serves and the well-known path of the metadata. */
    companion object {
        const val PATH = "/__nextgen"
        const val WELL_KNOWN = "/.well-known/oauth-authorization-server" + PATH + "/oauth/"
        private const val MAX_BODY = 1 shl 20
        private const val FOREIGN = "foreign"
        private const val SAFE_CHARACTERS = "-_.!~*'();/:@&=+\$,"
        private val HTTP_SCHEME = Regex("https?")
        private val ENCODED_SLASH = Regex("(?i).*%2f.*")
        private val ESCAPED_SEGMENTS = Regex("(?s).*((^|/)\\.{1,2}(/|\$)|//|\\\\).*")
        private val METADATA_PREFIX =
            Regex("^/\\.well-known/(oauth-authorization-server|openid-configuration)")
        private val MAPPED_IPV4 = Regex("(?i)^::ffff:(?=\\d+\\.)")

        private fun decoded(path: String): String? =
            try {
                URLDecoder.decode(path.replace("+", "%2B"), StandardCharsets.UTF_8)
            } catch (e: IllegalArgumentException) {
                null
            }

        private fun foreignIssuer(): ZitadelHttpResponse =
            ZitadelHttpResponse.json(
                    404,
                    "{\"error\":\"invalid_request\",\"error_description\":\"no authorization server at this issuer\"}",
                )
                .withHeader("cache-control", "no-store")

        private fun unreachable(): ZitadelHttpResponse =
            ZitadelHttpResponse.of(502, "{\"title\":\"ZITADEL is not reachable\",\"status\":502}")
                .withHeader("content-type", "application/problem+json")

        private fun encodePath(path: String): String {
            val out = StringBuilder()
            for (byte in path.toByteArray(StandardCharsets.UTF_8)) {
                val value = byte.toInt() and 0xff
                val c = value.toChar()
                if (value < 128 && (c.isLetterOrDigit() || SAFE_CHARACTERS.indexOf(c) >= 0)) {
                    out.append(c)
                } else {
                    out.append(String.format(Locale.ROOT, "%%%02X", value))
                }
            }
            return out.toString()
        }
    }
}
