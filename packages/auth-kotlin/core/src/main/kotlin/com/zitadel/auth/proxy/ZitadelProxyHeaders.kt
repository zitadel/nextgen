package com.zitadel.auth.proxy

import com.zitadel.auth.internal.Urls
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import java.net.URI
import java.util.Locale

/**
 * What the hosted proxy sends to the server and what it gives back. The request side drops the
 * hop-by-hop headers, the caller's own `cookie`, `forwarded` and `x-forwarded-*` headers, and every
 * `x-zitadel-*` header except the CSRF one. It then sets the headers that the library sets: the
 * prefix, the host and the scheme of the application, the login path, and the forwarded-for chain.
 * The response side passes the answer on, renames the server's session cookie to the application's
 * cookie, and keeps only a redirect that stays on the application. [loginPath], [peer] and
 * [sharedCookie] may be null. The shared cookie is a session token, so the text form names the
 * class only.
 */
class ZitadelProxyHeaders(
    val appCookie: String,
    val app: URI,
    val loginPath: String?,
    val peer: String?,
    val trusted: Boolean,
    val sharedCookie: String?,
) {
    /**
     * The headers to send to the server, with the names in lower case. The result is a new map, so
     * the caller may add headers to it. A cookie of the server is kept only under its own name, and
     * the `_z` cookies of the library pass with it.
     */
    fun request(incoming: Map<String, List<String>>): MutableMap<String, List<String>> {
        val out = LinkedHashMap<String, List<String>>()
        incoming.forEach { (name, values) -> out[name.lowercase(Locale.ROOT)] = values }
        val hops = ArrayList(DROPPED)
        for (value in out["connection"] ?: emptyList()) {
            for (one in value.split(",")) {
                hops.add(one.trim { Character.isWhitespace(it) }.lowercase(Locale.ROOT))
            }
        }
        val cookie = (out["cookie"] ?: emptyList()).joinToString("; ")
        val forwardedFor = (out["x-forwarded-for"] ?: emptyList()).joinToString(", ")
        hops.forEach { out.remove(it) }
        out.keys.removeAll {
            (it.startsWith("x-zitadel-") && it != "x-zitadel-csrf") || it.startsWith("x-forwarded-")
        }
        val cookies = ArrayList<String>()
        var own: String? = sharedCookie
        for (part in cookie.split(";")) {
            val at = part.indexOf('=')
            if (at <= 0) {
                continue
            }
            val name = part.substring(0, at).trim { Character.isWhitespace(it) }
            val value = part.substring(at + 1).trim { Character.isWhitespace(it) }
            if (name == appCookie) {
                own = value
            } else if (bare(name).startsWith("_z")) {
                cookies.add("$name=$value")
            }
        }
        if (own != null && own.isNotEmpty()) {
            cookies.add("__Host-$SERVER_COOKIE=$own")
        }
        if (cookies.isNotEmpty()) {
            out["cookie"] = listOf(cookies.joinToString("; "))
        }
        out["x-forwarded-prefix"] = listOf(ZitadelHostedProxy.PATH)
        out["x-forwarded-host"] = listOf(Urls.host(app).orEmpty())
        out["x-forwarded-proto"] = listOf(app.scheme)
        if (loginPath != null && loginPath.isNotEmpty()) {
            out["x-zitadel-login-path"] =
                listOf(loginPath.substringBefore('?').substringBefore('#'))
        }
        val chain = ArrayList<String>()
        if (trusted && forwardedFor.isNotEmpty()) {
            chain.add(forwardedFor)
        }
        if (peer != null && peer.isNotEmpty()) {
            chain.add(peer)
        }
        if (chain.isNotEmpty()) {
            out["x-forwarded-for"] = listOf(chain.joinToString(", "))
        }
        return out
    }

    /**
     * The answer of the server for the caller. A `Set-Cookie` of the server's session cookie
     * becomes the cookie of the application, with `HttpOnly`, `SameSite=Lax`, `Path=/` and, on
     * HTTPS, `Secure`, and it is never cached. Other server cookies named `zitadel_session_*` are
     * dropped, and the rest pass on. A `Location` that leaves the application is turned into a path
     * on it, and a location that cannot be turned is dropped.
     */
    fun response(incoming: ZitadelHttpResponse, request: ZitadelHttpRequest): ZitadelHttpResponse {
        val headers = LinkedHashMap<String, List<String>>()
        val cookies = ArrayList<String>()
        var moved: String? = null
        for ((name, values) in incoming.headers) {
            when (name.lowercase(Locale.ROOT)) {
                "set-cookie" -> cookies.addAll(values)
                "location" -> moved = values.firstOrNull()
                "content-encoding",
                "content-length",
                "transfer-encoding",
                "connection",
                ":status" -> Unit
                else -> headers[name] = values
            }
        }
        var out = ZitadelHttpResponse(incoming.status, headers, incoming.body)
        for (cookie in cookies) {
            val parts = cookie.split(";")
            val pair = parts[0].trim { Character.isWhitespace(it) }
            val at = pair.indexOf('=')
            val name = if (at < 0) "" else pair.substring(0, at)
            if (bare(name) == SERVER_COOKIE) {
                val kept = arrayListOf("$appCookie=${pair.substring(at + 1)}", "Path=/")
                for (part in parts.drop(1).dropLastWhile { it.isEmpty() }) {
                    val attribute = part.trim { Character.isWhitespace(it) }
                    if (!ATTRIBUTE.matches(attribute)) {
                        kept.add(attribute)
                    }
                }
                kept.add("HttpOnly")
                kept.add("SameSite=Lax")
                if (appCookie.startsWith("__Host-")) {
                    kept.add("Secure")
                }
                out =
                    out.addHeader("set-cookie", kept.joinToString("; "))
                        .withHeader("cache-control", "private, no-store")
            } else if (!bare(name).startsWith("${SERVER_COOKIE}_")) {
                out = out.addHeader("set-cookie", cookie)
            }
        }
        val target = moved?.let { location(it, request.url) }
        return if (target == null) out else out.withHeader("location", target)
    }

    companion object {
        internal const val SERVER_COOKIE = "zitadel_session"
        private val DROPPED =
            listOf(
                "proxy-authorization",
                "accept-encoding",
                "cookie",
                "forwarded",
                "host",
                "connection",
                "content-length",
                "keep-alive",
                "transfer-encoding",
                "te",
                "upgrade",
                "expect",
            )
        private val ATTRIBUTE = Regex("(?i)^(path|domain|httponly|samesite|secure)(=.*|$)")
        private val UNSAFE_LOCATION = Regex("(?s).*[\\\\\r\n].*")
        private val FOREIGN_SCHEME = Regex("(?is)^(?!https?:)[a-z][a-z0-9+.-]*:.*")

        /**
         * The name of a cookie without its `__Host-` prefix, so that the application and the server
         * names compare. A name without the prefix is returned unchanged.
         */
        internal fun bare(name: String): String = name.removePrefix("__Host-")

        private fun location(value: String, request: URI): String? {
            if (
                value.isEmpty() || UNSAFE_LOCATION.matches(value) || FOREIGN_SCHEME.matches(value)
            ) {
                return null
            }
            return try {
                val target = request.resolve(value)
                "/" +
                    Urls.path(target).trimStart('/') +
                    (target.rawQuery?.let { "?$it" } ?: "") +
                    (target.rawFragment?.let { "#$it" } ?: "")
            } catch (e: IllegalArgumentException) {
                null
            }
        }
    }

    /**
     * The text form of the headers. It names the class only, because the shared cookie is a session
     * token.
     */
    override fun toString(): String = "ZitadelProxyHeaders"
}
