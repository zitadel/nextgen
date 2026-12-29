package com.zitadel.auth.policy

import com.zitadel.auth.internal.Json
import java.math.BigDecimal
import java.math.BigInteger
import java.util.Locale

/**
 * The strict reading of an MCP message. A request is read with [parseStrict], which refuses
 * repeated keys, keys that differ from a protocol key only in case, numbers that lose digits in the
 * parameters and members of the wrong type. [LISTINGS] says how each list answer is filtered.
 */
internal object Message {
    /** The methods that a client may call without a token, and that do not need a decision. */
    val OPEN: Set<String> =
        setOf(
            "initialize",
            "ping",
            "server/discover",
            "tools/list",
            "prompts/list",
            "resources/list",
            "resources/templates/list",
        )

    /**
     * The field of the result, the list of the rules, the key of an item, and the method that uses
     * an item.
     */
    data class Listing(val field: String, val list: String, val key: String, val method: String)

    /** The list answers that are filtered, by the method that asks for them. */
    val LISTINGS: Map<String, Listing> =
        mapOf(
            "tools/list" to Listing("tools", "tools", "name", "tools/call"),
            "prompts/list" to Listing("prompts", "prompts", "name", "prompts/get"),
            "resources/list" to Listing("resources", "resources", "uri", "resources/read"),
            "resources/templates/list" to
                Listing("resourceTemplates", "resources", "uriTemplate", ""),
        )

    private val PROTOCOL: List<String> =
        listOf(
            "jsonrpc",
            "id",
            "method",
            "params",
            "name",
            "uri",
            "arguments",
            "ref",
            "type",
            "result",
            "error",
        )

    /** The key folded to the case that the protocol uses, for the comparison of keys. */
    fun fold(key: String): String = key.uppercase(Locale.ROOT).lowercase(Locale.ROOT)

    /**
     * Reads a request. A repeated key, a key in another case, a number that a double would change
     * in the parameters, and a member of the wrong type all throw an [IllegalArgumentException].
     */
    fun parseStrict(text: String): Any? {
        val value = Json.parseUnique(text)
        walk(value, inArguments = false, inParams = false)
        checkTypes(value)
        return value
    }

    private fun walk(value: Any?, inArguments: Boolean, inParams: Boolean) {
        when (value) {
            is Map<*, *> ->
                value.forEach { (k, v) ->
                    val key = k as? String ?: throw IllegalArgumentException("key is not text")
                    if (
                        key.contains('\u017F') ||
                            key.contains('\u212A') ||
                            (!inArguments &&
                                PROTOCOL.any { known ->
                                    known != key && known == fold(key)
                                })
                    ) {
                        throw IllegalArgumentException("key in another case")
                    }
                    walk(v, inArguments || key == "arguments", inParams || key == "params")
                }
            is List<*> -> value.forEach { walk(it, inArguments, inParams) }
            else ->
                if (
                    inParams &&
                        (value is BigDecimal ||
                            value is BigInteger ||
                            (value is Long && (value > 1L shl 53 || value < -(1L shl 53))))
                ) {
                    throw IllegalArgumentException("number that loses digits")
                }
        }
    }

    private fun members(value: Any?, vararg texts: String): Map<String, Any?> {
        if (value == null) {
            return emptyMap()
        }
        if (value !is Map<*, *>) {
            throw IllegalArgumentException("not an object")
        }
        val map = Json.map(value)
        for (key in texts) {
            val item = map[key]
            if (item != null && item !is String) {
                throw IllegalArgumentException("$key is not a text")
            }
        }
        return map
    }

    private fun checkTypes(message: Any?) {
        if (message == null) {
            throw IllegalArgumentException("not a message")
        }
        if (message is List<*>) {
            return
        }
        val top = members(message, "method")
        val read = members(top["params"], "name", "uri", "taskId")
        members(read["arguments"])
        val named =
            if (top["method"] == "completion/complete") members(read["ref"], "type", "name", "uri")
            else read
        val names = "${named.getOrDefault("name", "")}${named.getOrDefault("uri", "")}"
        if (names.codePoints().anyMatch { c -> c == 0xFFFD || (c in 0xD800..0xDFFF) }) {
            throw IllegalArgumentException("broken text")
        }
    }
}
