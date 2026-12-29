package com.zitadel.auth.session

import com.zitadel.auth.port.ZitadelHttpResponse

/**
 * The cookies of the library. A name is prefixed with `__Host-` when the cookie is secure, and
 * every cookie has the path `/`, `HttpOnly` and `SameSite=Lax`. A `null` maximum age makes a
 * session cookie that ends with the browser. A zero maximum age removes the cookie.
 */
object ZitadelCookie {
    /**
     * The name of a cookie. A secure cookie gets the `__Host-` prefix, which the browser checks for
     * the path `/`, no domain and the `Secure` flag.
     */
    fun name(name: String, secure: Boolean): String = if (secure) "__Host-$name" else name

    /**
     * The `Set-Cookie` value of a cookie. A `null` maximum age leaves `Max-Age` out. The value is
     * not encoded, so the caller passes text that needs no escaping, such as a sealed value.
     */
    fun set(name: String, value: String, maxAgeSeconds: Long?, secure: Boolean): String {
        val maxAge = if (maxAgeSeconds == null) "" else "; Max-Age=$maxAgeSeconds"
        val secureFlag = if (secure) "; Secure" else ""
        return "$name=$value; Path=/$maxAge; HttpOnly; SameSite=Lax$secureFlag"
    }

    /**
     * The response with one `set-cookie` header for each value, in the order given. The response is
     * not changed; the returned response carries the headers.
     */
    fun apply(response: ZitadelHttpResponse, cookies: List<String>): ZitadelHttpResponse {
        var out = response
        for (cookie in cookies) {
            out = out.addHeader("set-cookie", cookie)
        }
        return out
    }
}
