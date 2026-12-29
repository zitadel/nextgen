package com.zitadel.auth.resource

import com.zitadel.auth.internal.Params
import com.zitadel.auth.port.ZitadelHttpRequest
import java.util.Locale

/**
 * The token that a request sends, with the scheme that it names. The scheme is `bearer`, `dpop`, or
 * an empty string when the request names no scheme that this library reads. A token in the query of
 * the request, an empty Bearer or DPoP value and a value with a space or a comma are marked
 * [invalid], so that the resource refuses the request without reading a token from it. The token is
 * a secret, so [toString] prints only the scheme.
 */
class ZitadelSentToken(
    val scheme: String,
    val token: String?,
    val invalid: Boolean,
) {
    override fun toString(): String = "ZitadelSentToken[$scheme]"

    companion object {
        /**
         * The token of a request, read from the query first and then from the `Authorization`
         * header. A request with no header has no token and is not invalid. A header that names a
         * second scheme after a comma is marked invalid, and so is a Bearer or DPoP value that is
         * empty or holds a space.
         */
        fun read(request: ZitadelHttpRequest): ZitadelSentToken {
            val query = request.url.rawQuery
            if (query != null && Params.parse(query).get("access_token") != null) {
                return ZitadelSentToken("bearer", null, true)
            }
            val header = request.header("authorization") ?: return ZitadelSentToken("", null, false)
            val space = header.indexOf(' ')
            val scheme =
                (if (space < 0) header else header.substring(0, space)).lowercase(Locale.ROOT)
            val rest =
                if (space < 0) ""
                else header.substring(space + 1).trim { Character.isWhitespace(it) }
            if (scheme == "bearer" || scheme == "dpop") {
                val bad = rest.isEmpty() || Regex("(?s).*[\\s,].*").matches(rest)
                return ZitadelSentToken(scheme, if (bad) null else rest, bad)
            }
            val second = Regex("(?is).*,\\s*(bearer|dpop)(\\s.*|$)").matches(header)
            return ZitadelSentToken(if (second) "bearer" else "", null, second)
        }

        /**
         * Whether a Bearer or DPoP scheme is named in any `Authorization` value of the request,
         * even when its token is missing or bad. The resource uses it to decide between a challenge
         * for a token and a refusal for another scheme.
         */
        fun carries(request: ZitadelHttpRequest): Boolean =
            request.headerValues("authorization").any { value ->
                val scheme =
                    value.trim { Character.isWhitespace(it) }.split(Regex("\\s+"), 2).first()
                scheme.equals("bearer", ignoreCase = true) ||
                    scheme.equals("dpop", ignoreCase = true)
            }
    }
}
