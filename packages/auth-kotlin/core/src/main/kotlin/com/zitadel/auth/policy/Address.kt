package com.zitadel.auth.policy

import com.zitadel.auth.internal.Urls
import java.net.URLDecoder
import java.nio.charset.StandardCharsets
import java.util.Locale
import java.util.regex.Pattern

/**
 * Reads resource addresses, so that another spelling of a guarded address is not served. An address
 * that has more than one reading is refused by [readAsWritten], and [bare] gives the form that two
 * spellings of one resource share.
 */
internal object Address {
    private val HEX2 = Regex("[0-9A-Fa-f]{2}")

    private val UNRESERVED = Regex("[/\\\\%\\-._~0-9A-Za-z]")

    private val AUTHORITY = Regex("^//([^/?]*)")

    private val USER_INFO = Regex("""^([^:/?#]+://)[^/?#]*@""")

    private val QUERY_CUT = Regex("""\?""")

    private val TRAILING_DOTS = Regex("""\.*(?::(?=$))?$""")

    private val PORT_DOTS = Regex("""\.+(?=:\d+$)""")

    private val DEFAULT_PORT = Regex(""":(443|80)$""")

    private val EXPRESSION = Regex("""\{([^{}]*)}""")

    /** True if the address has only one reading. */
    fun readAsWritten(address: String): Boolean {
        val url = Urls.any(address) ?: return false
        val urlScheme = url.scheme ?: return false
        if (
            address.codePoints().anyMatch { c ->
                Character.isISOControl(c) || c == '\\'.code || c == '#'.code
            }
        ) {
            return false
        }
        val scheme = urlScheme.lowercase(Locale.ROOT)
        if (!address.startsWith("$scheme:")) {
            return false
        }
        var rest = address.substring(scheme.length + 1)
        if (rest.startsWith("//")) {
            val host = AUTHORITY.find(rest)?.groupValues?.get(1) ?: ""
            if (
                listOf("http", "https", "ws", "wss", "file").contains(scheme) &&
                    host != host.lowercase(Locale.ROOT)
            ) {
                return false
            }
            rest = rest.substring(2 + host.length)
        }
        var at = address.indexOf('%')
        while (at >= 0) {
            val hex = address.substring(at + 1, minOf(at + 3, address.length))
            val code = if (HEX2.matches(hex)) hex.toInt(16) else 0
            if (code < 0x20 || code == 0x7f || UNRESERVED.matches(code.toChar().toString())) {
                return false
            }
            at = address.indexOf('%', at + 1)
        }
        val segments = QUERY_CUT.split(rest)[0].split("/")
        for (i in segments.indices) {
            val dot = segments[i] == "." || segments[i] == ".."
            if (dot || (segments[i].isEmpty() && i != 0 && i != segments.size - 1)) {
                return false
            }
        }
        return true
    }

    /**
     * The address without the parts that two spellings may differ in: the user information, the
     * query,
     *
     * the dot segments and the default port.
     */
    fun bare(address: String): String {
        var href = address
        if (Urls.any(address) != null) {
            href = Urls.href(address) ?: address
        }
        href = USER_INFO.replaceFirst(href, "\$1")
        val path =
            try {
                URLDecoder.decode(
                    QUERY_CUT.split(href)[0].replace("+", "%2B"),
                    StandardCharsets.UTF_8,
                )
            } catch (e: IllegalArgumentException) {
                QUERY_CUT.split(href)[0]
            }
        val colon = path.indexOf(':') + 1
        val segments = ArrayList<String>()
        for (segment in path.substring(colon).split("/")) {
            if (segment.isNotEmpty() && segment != "." && segment != "..") {
                segments.add(segment)
            }
        }
        if (path.substring(colon).startsWith("//") && segments.isNotEmpty()) {
            var first = segments[0].lowercase(Locale.ROOT)
            first = TRAILING_DOTS.replaceFirst(first, "")
            first = PORT_DOTS.replaceFirst(first, "")
            first = DEFAULT_PORT.replaceFirst(first, "")
            segments[0] = first
        }
        return path.substring(0, colon).lowercase(Locale.ROOT) + segments.joinToString("/")
    }

    /**
     * A matcher of a URI template: `{a}` is one segment, `{+a}` and `{#a}` are any text, and the
     * other operators take the text that their prefix and separators allow.
     */
    fun template(template: String): Pattern {
        val out = StringBuilder()
        var from = 0
        for (found in EXPRESSION.findAll(template)) {
            out.append(Pattern.quote(template.substring(from, found.range.first)))
            val expression = found.groupValues[1]
            val operator = if (expression.isEmpty()) ' ' else expression[0]
            out.append(
                when (operator) {
                    '+',
                    '#' -> ".*?"
                    '?',
                    '&' -> "(?:\\" + operator + "[^#]*?)?"
                    '/' -> "(?:/[^/?#]*?)*"
                    '.',
                    ';' -> "(?:\\" + operator + "[^/?#]*?)?"
                    else -> "[^/,]+?"
                },
            )
            from = found.range.last + 1
        }
        out.append(Pattern.quote(template.substring(from)))
        return Pattern.compile(out.toString())
    }
}
