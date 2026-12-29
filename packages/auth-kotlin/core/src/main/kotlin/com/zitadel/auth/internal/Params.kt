package com.zitadel.auth.internal

import java.net.URLDecoder
import java.net.URLEncoder
import java.nio.charset.StandardCharsets

/**
 * Ordered form and query parameters, like `URLSearchParams`. A name may repeat, and the order of
 * the pairs is kept. It is not part of the public API.
 */
class Params() {
    private val entries = mutableListOf<Pair<String, String>>()

    /**
     * A copy of the parameters of another set, in the same order. Later changes to either set do
     * not reach the other.
     */
    constructor(other: Params) : this() {
        entries.addAll(other.entries)
    }

    /** Appends a name and value. It returns this set, so that calls can be chained. */
    fun add(name: String, value: String): Params {
        entries.add(Pair(name, value))
        return this
    }

    /**
     * Replaces the first value of a name and removes its other values, or appends the pair when the
     * name is absent. It returns this set, so that calls can be chained.
     */
    fun set(name: String, value: String): Params {
        val first = entries.indexOfFirst { it.first == name }
        if (first < 0) {
            return add(name, value)
        }
        entries[first] = Pair(name, value)
        for (j in entries.indices.reversed()) {
            if (j > first && entries[j].first == name) {
                entries.removeAt(j)
            }
        }
        return this
    }

    /** The first value of a name, or null when the name is absent. */
    fun get(name: String): String? = entries.firstOrNull { it.first == name }?.second

    /** Every value of a name, in order. An absent name gives an empty list. */
    fun all(name: String): List<String> = entries.filter { it.first == name }.map { it.second }

    /** The values of every name, with the names in the order in which they first appear. */
    fun grouped(): Map<String, List<String>> = entries.groupBy({ it.first }, { it.second })

    /** Every name once, in the order in which the names first appear. */
    fun names(): List<String> = entries.map { it.first }.distinct()

    /** Whether the set holds no pair. */
    fun isEmpty(): Boolean = entries.isEmpty()

    /** The form-encoded text of the pairs, joined with `&`. It never throws. */
    override fun toString(): String =
        entries.joinToString("&") { encode(it.first) + "=" + encode(it.second) }

    companion object {
        /**
         * A set of the name and value pairs, in order. A pair whose value is null is left out. A
         * name that is null throws an [IllegalArgumentException].
         */
        fun of(vararg pairs: String?): Params {
            val out = Params()
            for (i in pairs.indices step 2) {
                val value = pairs[i + 1]
                if (value != null) {
                    out.add(pairs[i] ?: throw IllegalArgumentException("a name is null"), value)
                }
            }
            return out
        }

        /**
         * The pairs of a query or form text, decoded as UTF-8. A leading `?` is removed, and an
         * empty pair is skipped. A pair without `=` has an empty value. Bad percent-encoding is
         * read with `+` as a space. A null text gives an empty set.
         */
        fun parse(query: String?): Params {
            val out = Params()
            if (query == null) {
                return out
            }
            val text = if (query.startsWith("?")) query.substring(1) else query
            for (pair in text.split("&")) {
                if (pair.isEmpty()) {
                    continue
                }
                val equals = pair.indexOf('=')
                val name = decode(if (equals < 0) pair else pair.substring(0, equals))
                val value = if (equals < 0) "" else decode(pair.substring(equals + 1))
                out.add(name, value)
            }
            return out
        }

        /**
         * The form-encoded text of a value, as UTF-8 with spaces written as `+`. It never throws.
         */
        fun encode(value: String): String = URLEncoder.encode(value, StandardCharsets.UTF_8)

        private fun decode(value: String): String =
            try {
                URLDecoder.decode(value, StandardCharsets.UTF_8)
            } catch (ignored: IllegalArgumentException) {
                value.replace('+', ' ')
            }
    }
}
