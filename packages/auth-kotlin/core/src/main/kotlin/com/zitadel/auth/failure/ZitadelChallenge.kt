package com.zitadel.auth.failure

import java.util.Locale
import java.util.regex.Pattern

/**
 * A `WWW-Authenticate` challenge, RFC 6750 and RFC 9470. It is built for a response with [toString]
 * and read from a request header with [parse]. Every field but the scheme may be null, and the
 * scheme defaults to `Bearer`. A value with a line break or a control character never reaches the
 * header line.
 */
data class ZitadelChallenge(
    val scheme: String,
    val realm: String?,
    val error: String?,
    val errorDescription: String?,
    val scope: List<String>?,
    val acrValues: List<String>?,
    val maxAgeSeconds: Long?,
    val resourceMetadata: String?,
    val algs: List<String>?,
) {

    /**
     * The header value of this challenge. Empty fields are left out, and [maxAgeSeconds] is written
     * without quotes.
     */
    override fun toString(): String {
        val list = mutableListOf<String>()
        add(list, "realm", realm)
        add(list, "error", error)
        add(list, "error_description", errorDescription)
        add(list, "scope", scope?.joinToString(" "))
        add(list, "acr_values", acrValues?.joinToString(" "))
        add(list, "max_age", maxAgeSeconds?.toString())
        add(list, "resource_metadata", resourceMetadata)
        add(list, "algs", algs?.joinToString(" "))
        return if (list.isEmpty()) scheme else scheme + " " + list.joinToString(", ")
    }

    /**
     * The builder of a challenge. Every setter accepts null, which leaves the field empty, and the
     * scheme that is null becomes `Bearer`.
     */
    class Builder {
        private var scheme: String? = null
        private var realm: String? = null
        private var error: String? = null
        private var errorDescription: String? = null
        private var scope: List<String>? = null
        private var acrValues: List<String>? = null
        private var maxAgeSeconds: Long? = null
        private var resourceMetadata: String? = null
        private var algs: List<String>? = null

        fun scheme(value: String?): Builder {
            scheme = value
            return this
        }

        fun realm(value: String?): Builder {
            realm = value
            return this
        }

        fun error(value: String?): Builder {
            error = value
            return this
        }

        fun errorDescription(value: String?): Builder {
            errorDescription = value
            return this
        }

        fun scope(value: List<String>?): Builder {
            scope = value
            return this
        }

        fun acrValues(value: List<String>?): Builder {
            acrValues = value
            return this
        }

        fun maxAgeSeconds(value: Long?): Builder {
            maxAgeSeconds = value
            return this
        }

        fun resourceMetadata(value: String?): Builder {
            resourceMetadata = value
            return this
        }

        fun algs(value: List<String>?): Builder {
            algs = value
            return this
        }

        /**
         * The challenge with the values set so far. The lists are copied, so later changes do not
         * reach it.
         */
        fun build(): ZitadelChallenge =
            ZitadelChallenge(
                scheme ?: "Bearer",
                realm,
                error,
                errorDescription,
                scope?.toList(),
                acrValues?.toList(),
                maxAgeSeconds,
                resourceMetadata,
                algs?.toList(),
            )
    }

    companion object {
        private val PARAMETER: Pattern =
            Pattern.compile(
                "([A-Za-z0-9_.-]++)(?:\\s*+(=)\\s*+(?:\"([^\"\\\\]*+(?:\\\\.[^\"\\\\]*+)*+)(\"?)|([^\\s,\"]*+)))?",
            )
        private val SCHEME: Pattern = Pattern.compile("^\\s*+(\\S++)\\s*+(.*)$", Pattern.DOTALL)

        /** A new builder with no values set. */
        fun builder(): Builder = Builder()

        /**
         * The first Bearer or DPoP challenge of the header values, or null if none is one.
         * Parameter names are read without regard to case. A quoted value that never ends is read
         * as empty, and a `max_age` that is not a number of up to 18 digits is left out. A hostile
         * header costs one pass over its text.
         */
        fun parse(vararg headers: String): ZitadelChallenge? {
            for (header in headers) {
                val start = SCHEME.matcher(header)
                if (!start.matches()) {
                    continue
                }
                val name: String = start.group(1)
                if (
                    !name.equals("bearer", ignoreCase = true) &&
                        !name.equals("dpop", ignoreCase = true)
                ) {
                    continue
                }
                val found = HashMap<String, String>()
                val match = PARAMETER.matcher(start.group(2))
                while (match.find()) {
                    if (match.group(2) == null) {
                        continue
                    }
                    val value =
                        if (match.group(4) == "\"") {
                            match.group(3).replace(Regex("\\\\(.)"), "\$1")
                        } else {
                            match.group(5) ?: ""
                        }
                    found[match.group(1).lowercase(Locale.ROOT)] = value
                }
                val age = found["max_age"]
                val maxAge =
                    if (age != null && age.matches(Regex("\\d{1,18}"))) age.toLong() else null
                return ZitadelChallenge(
                    name,
                    found["realm"],
                    found["error"],
                    found["error_description"],
                    words(found["scope"]),
                    words(found["acr_values"]),
                    maxAge,
                    found["resource_metadata"],
                    words(found["algs"]),
                )
            }
            return null
        }

        private fun words(value: String?): List<String>? =
            value?.split(Regex("\\s+"))?.filter { it.isNotEmpty() }

        private fun add(list: MutableList<String>, name: String, value: String?) {
            if (value.isNullOrEmpty()) {
                return
            }
            if (name == "max_age") {
                list.add("$name=$value")
                return
            }
            val escaped =
                value.replace(Regex("[\r\n\u0000]"), "").replace(Regex("([\"\\\\])"), "\\\\\$1")
            list.add("$name=\"$escaped\"")
        }
    }
}
