package com.zitadel.auth.internal

import java.math.BigDecimal
import java.math.BigInteger
import java.util.Locale

/**
 * A strict JSON reader and writer (RFC 8259). Objects are maps, arrays are lists, integers are
 * [Long] or, when they do not fit a [Long], [BigInteger], and other numbers are [Double]. No
 * integer is passed through a [Double]. It is not part of the public API.
 */
object Json {
    /**
     * Valid JSON that is beyond what this reader takes. It is not an [IllegalArgumentException], so
     * that a filter cannot take it for text that is not JSON and pass it on.
     */
    class TooDeep internal constructor() : RuntimeException("JSON nested too deeply")

    /**
     * The value of the text, or null for JSON null. A repeated key keeps the last value. Text that
     * is not JSON throws an [IllegalArgumentException].
     */
    fun parse(text: String): Any? = Reader(text, unique = false, answer = false).document()

    /**
     * Like [parse], but refuses a repeated key and keys that differ only in case. A number that a
     * [Double] would change is kept exactly as a [BigDecimal]. Text that is not JSON throws an
     * [IllegalArgumentException].
     */
    fun parseUnique(text: String): Any? = Reader(text, unique = true, answer = false).document()

    /**
     * Reads what a server answered. A client reads it without the limits that requests and tokens
     * have, so the filter of the answer does too. Text that is not JSON throws an
     * [IllegalArgumentException].
     *
     * @throws TooDeep for more levels than any answer has
     */
    fun parseAnswer(text: String): Any? = Reader(text, unique = false, answer = true).document()

    /**
     * The object of the text. Text that is not a JSON object throws an [IllegalArgumentException].
     */
    fun `object`(text: String): Map<String, Any?> =
        asObject(parse(text)) ?: throw IllegalArgumentException("not an object")

    /**
     * The value as an object, or an empty map when the value is not an object. Keys that are not
     * text are left out.
     */
    fun map(value: Any?): Map<String, Any?> = asObject(value) ?: emptyMap()

    /** The value as a list, or an empty list when the value is not a list. It never throws. */
    fun list(value: Any?): List<Any?> = if (value is List<*>) value else emptyList()

    /**
     * The value as non-empty text, or null when the value is not text or is empty. It never throws.
     */
    fun text(value: Any?): String? = if (value is String && value.isNotEmpty()) value else null

    /**
     * The non-empty texts of a value that is a text or a list. Items that are not non-empty text
     * are left out, and a value that is neither text nor a list gives an empty list.
     */
    fun texts(value: Any?): List<String> {
        val items: List<Any?> = if (value is List<*>) value else listOf(value)
        return buildList {
            for (item in items) {
                val found = text(item)
                if (found != null) {
                    add(found)
                }
            }
        }
    }

    /**
     * An ordered map from name and value pairs. A pair whose value is null is left out. A name that
     * is not text throws an [IllegalArgumentException].
     */
    fun of(vararg pairs: Any?): Map<String, Any> {
        val out = LinkedHashMap<String, Any>()
        for (i in pairs.indices step 2) {
            val value = pairs[i + 1]
            if (value != null) {
                val name =
                    pairs[i] as? String ?: throw IllegalArgumentException("a name is not text")
                out[name] = value
            }
        }
        return out
    }

    /**
     * The compact text of a value, like `JSON.stringify`. A value that is not one of the JSON types
     * throws an [IllegalArgumentException], so that no object is written by accident.
     */
    fun write(value: Any?): String {
        val out = StringBuilder()
        write(out, value)
        return out.toString()
    }

    private fun asObject(value: Any?): Map<String, Any?>? {
        if (value !is Map<*, *>) {
            return null
        }
        return buildMap<String, Any?> {
            value.forEach { (key, item) ->
                if (key is String) {
                    put(key, item)
                }
            }
        }
    }

    private fun write(out: StringBuilder, value: Any?) {
        when (value) {
            null -> out.append("null")
            is String -> quote(out, value)
            is Boolean -> out.append(value)
            is Double -> writeDouble(out, value)
            is Number -> out.append(value.toString())
            is Map<*, *> -> writeMap(out, value)
            is Iterable<*> -> writeList(out, value)
            else -> throw IllegalArgumentException("not a JSON value: " + value.javaClass.name)
        }
    }

    private fun writeDouble(out: StringBuilder, value: Double) {
        if (value.isNaN() || value.isInfinite()) {
            out.append("null")
        } else if (value == Math.rint(value) && Math.abs(value) < 1e15) {
            out.append(value.toLong())
        } else {
            out.append(BigDecimal.valueOf(value).toString())
        }
    }

    private fun writeMap(out: StringBuilder, value: Map<*, *>) {
        out.append('{')
        var first = true
        for ((key, item) in value) {
            if (!first) {
                out.append(',')
            }
            first = false
            quote(out, key.toString())
            out.append(':')
            write(out, item)
        }
        out.append('}')
    }

    private fun writeList(out: StringBuilder, value: Iterable<*>) {
        out.append('[')
        var first = true
        for (item in value) {
            if (!first) {
                out.append(',')
            }
            first = false
            write(out, item)
        }
        out.append(']')
    }

    private fun quote(out: StringBuilder, text: String) {
        out.append('"')
        for (c in text) {
            when (c) {
                '"' -> out.append("\\\"")
                '\\' -> out.append("\\\\")
                '\n' -> out.append("\\n")
                '\r' -> out.append("\\r")
                '\t' -> out.append("\\t")
                '\b' -> out.append("\\b")
                '\u000C' -> out.append("\\f")
                else -> {
                    if (c.code < 0x20) {
                        out.append("\\u").append(c.code.toString(16).padStart(4, '0'))
                    } else {
                        out.append(c)
                    }
                }
            }
        }
        out.append('"')
    }

    private class Reader(
        private val text: String,
        private val unique: Boolean,
        private val answer: Boolean,
    ) {
        private var at = 0
        private var depth = 0

        fun document(): Any? {
            val value = value()
            space()
            if (at != text.length) {
                throw bad()
            }
            return value
        }

        private fun space() {
            while (at < text.length && " \t\r\n".indexOf(text[at]) >= 0) {
                at++
            }
        }

        private fun peek(): Char {
            if (at >= text.length) {
                throw bad()
            }
            return text[at]
        }

        private fun take(c: Char): Boolean {
            space()
            if (at < text.length && text[at] == c) {
                at++
                return true
            }
            return false
        }

        private fun value(): Any? {
            space()
            val c = peek()
            if (c == '{') {
                at++
                enter()
                val out = LinkedHashMap<String, Any?>()
                val folded: MutableSet<String>? = if (unique) HashSet() else null
                if (!take('}')) {
                    do {
                        space()
                        val key = string()
                        if (
                            folded != null &&
                                !folded.add(key.uppercase(Locale.ROOT).lowercase(Locale.ROOT))
                        ) {
                            throw bad()
                        }
                        if (!take(':')) {
                            throw bad()
                        }
                        out[key] = value()
                    } while (take(','))
                    if (!take('}')) {
                        throw bad()
                    }
                }
                depth--
                return out
            }
            if (c == '[') {
                at++
                enter()
                val out = ArrayList<Any?>()
                if (!take(']')) {
                    do {
                        out.add(value())
                    } while (take(','))
                    if (!take(']')) {
                        throw bad()
                    }
                }
                depth--
                return out
            }
            if (c == '"') {
                return string()
            }
            if (text.startsWith("true", at)) {
                at += 4
                return true
            }
            if (text.startsWith("false", at)) {
                at += 5
                return false
            }
            if (text.startsWith("null", at)) {
                at += 4
                return null
            }
            return number()
        }

        private fun enter() {
            depth += 1
            val limit = if (answer) MAX_ANSWER_DEPTH else MAX_DEPTH
            if (depth > limit) {
                if (answer) {
                    throw TooDeep()
                }
                throw bad()
            }
        }

        private fun string(): String {
            if (peek() != '"') {
                throw bad()
            }
            at++
            val out = StringBuilder()
            while (true) {
                val c = peek()
                at++
                if (c == '"') {
                    return out.toString()
                }
                if (c.code < 0x20) {
                    throw bad()
                }
                if (c != '\\') {
                    out.append(c)
                    continue
                }
                val e = peek()
                at++
                when (e) {
                    '"',
                    '\\',
                    '/' -> out.append(e)
                    'b' -> out.append('\b')
                    'f' -> out.append('\u000C')
                    'n' -> out.append('\n')
                    'r' -> out.append('\r')
                    't' -> out.append('\t')
                    'u' -> {
                        if (at + 4 > text.length || !HEX4.matches(text.substring(at, at + 4))) {
                            throw bad()
                        }
                        out.append(text.substring(at, at + 4).toInt(16).toChar())
                        at += 4
                    }
                    else -> throw bad()
                }
            }
        }

        private fun digits() {
            val start = at
            while (at < text.length && text[at] in '0'..'9') {
                at++
            }
            if (at == start) {
                throw bad()
            }
        }

        private fun number(): Any {
            val start = at
            if (peek() == '-') {
                at++
            }
            if (peek() == '0') {
                at++
            } else {
                digits()
            }
            var fraction = false
            if (at < text.length && text[at] == '.') {
                at++
                digits()
                fraction = true
            }
            if (at < text.length && (text[at] == 'e' || text[at] == 'E')) {
                at++
                if (peek() == '+' || peek() == '-') {
                    at++
                }
                digits()
                fraction = true
            }
            val found = text.substring(start, at)
            if (!answer && found.length > 100) {
                throw bad()
            }
            if (!fraction) {
                if (unique && found.length >= 19) {
                    return exact(found)
                }
                return found.toLongOrNull() ?: wholeNumber(found)
            }
            val value = found.toDouble()
            return if (unique && losesDigits(found, value)) exact(found) else value
        }

        private fun wholeNumber(found: String): Any =
            if (found.length <= 100) BigInteger(found) else found.toDouble()

        private fun losesDigits(found: String, value: Double): Boolean {
            if (value.isInfinite()) {
                return true
            }
            return exact(found).compareTo(BigDecimal.valueOf(value)) != 0
        }
    }

    private const val MAX_DEPTH = 64

    private const val MAX_ANSWER_DEPTH = 1000

    private val HEX4 = Regex("[0-9a-fA-F]{4}")

    private fun bad(cause: Throwable? = null): IllegalArgumentException =
        IllegalArgumentException("not JSON", cause)

    private fun exact(found: String): BigDecimal =
        try {
            BigDecimal(found)
        } catch (e: NumberFormatException) {
            throw bad(e)
        }
}
