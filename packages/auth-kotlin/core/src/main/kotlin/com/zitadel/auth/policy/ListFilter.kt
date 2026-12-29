package com.zitadel.auth.policy

import com.zitadel.auth.authzen.ZitadelCoazEvaluator
import com.zitadel.auth.authzen.ZitadelEvaluation
import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Warnings
import com.zitadel.auth.port.ZitadelHttpResponse
import java.util.Locale

/**
 * Takes out of the lists what the caller may not see. It fails closed: an answer that cannot be
 * read, or a rule that cannot be checked, drops the entry or refuses the whole list, and never
 * passes it on. An entry is kept only when every rule that names it allows the caller, and a list
 * of server-side entries that a COAZ mapping guards is checked question by question.
 */
internal class ListFilter(private val source: Source) {
    /**
     * One entry of a list: how a name matches it, its `_meta`, its address, and the names of its
     * arguments.
     */
    class Entry(
        val match: (String) -> Boolean,
        val meta: Any?,
        val address: String?,
        val names: List<String>,
    )

    /** The entries of the tools, prompts and resources of a server. */
    class Rules(val tools: List<Entry>, val prompts: List<Entry>, val resources: List<Entry>) {
        /**
         * The entries of the list with the name [list]. Anything that is not a prompt or a tool is
         * a resource.
         */
        fun of(list: String): List<Entry> =
            when (list) {
                "tools" -> tools
                "prompts" -> prompts
                else -> resources
            }
    }

    /**
     * What the filter needs from the endpoint: the decision point, the rules and the calls to the
     * server.
     */
    interface Source {
        /** The decision point of the COAZ mappings, or null when there is none. */
        fun coaz(): ZitadelCoazEvaluator?

        /** Whether the entries that have no rule of their own are shown to everyone. */
        fun visibleToEveryone(): Boolean

        /**
         * Called when the server says that a list has changed, so that the rules are read again.
         */
        fun changed()

        /** The rules of the server, read as the caller that the filter serves. */
        fun load(): Rules

        /** A request to the server for the next page of a list. */
        fun call(method: String, params: Map<String, Any?>): Map<String, Any?>

        /** Whether the caller may call the entry with the rule [meta] in the list [list]. */
        fun mayCall(meta: Any?, principal: ZitadelPrincipal?, list: String): Boolean

        /** The questions of a mapped call, or null for a method that the mappings do not cover. */
        fun questions(
            principal: ZitadelPrincipal?,
            message: Map<String, Any?>,
            mappings: List<Any?>,
        ): List<ZitadelEvaluation>?
    }

    /** The filter of a list answer, and of the events of a stream. */
    fun filtered(
        response: ZitadelHttpResponse,
        listing: Message.Listing?,
        principal: ZitadelPrincipal?,
        id: Any?,
    ): ZitadelHttpResponse {
        if (!response.ok() || response.body.isEmpty()) {
            return response
        }
        val header = response.header("content-type")
        val type =
            header
                ?.split(";", limit = 2)
                ?.get(0)
                ?.trim { Character.isWhitespace(it) }
                ?.lowercase(Locale.ROOT) ?: ""
        val text = withoutMark(response.text())
        if (type == "text/event-stream") {
            val out = StringBuilder()
            for (block in text.replace(CRLF, "\n").split("\n\n")) {
                if (block.isNotEmpty()) {
                    out.append(event(block, listing, principal, id)).append("\n\n")
                }
            }
            return response.withBody(Bytes.utf8(out.toString()))
        }
        if (type != "application/json") {
            return if (listing == null) response else error(id, -32603)
        }
        val out = message(text, listing, principal, id, text)
        return response.withBody(Bytes.utf8(out ?: text))
    }

    /**
     * The filtered text of one event of a stream, or the event as it is when it carries no list.
     */
    fun event(
        event: String,
        listing: Message.Listing?,
        principal: ZitadelPrincipal?,
        id: Any?,
    ): String {
        val lines = event.split("\n")
        val data =
            lines
                .filter { isData(it) }
                .map { line -> if (line.length <= 5) "" else line.substring(5).removePrefix(" ") }
                .joinToString("\n")
        if (data.all { Character.isWhitespace(it) }) {
            return event
        }
        val out = message(data, listing, principal, id, null)
        if (data == out) {
            return event
        }
        val kept = ArrayList<String>(lines.filter { !isData(it) })
        if (out != null) {
            kept.add("data: $out")
        }
        return kept.joinToString("\n")
    }

    private fun unavailable(): ZitadelAuthException =
        ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE)

    private fun message(
        json: String,
        listing: Message.Listing?,
        principal: ZitadelPrincipal?,
        id: Any?,
        unreadable: String?,
    ): String? {
        var current: Any? = id
        try {
            val parsed: Any? =
                try {
                    Json.parseAnswer(json)
                } catch (e: IllegalArgumentException) {
                    if (listing == null) {
                        return unreadable
                    }
                    throw e
                }
            if (parsed is List<*>) {
                throw unavailable()
            }
            val message = Json.map(parsed)
            if (CHANGED.matches(message["method"].toString())) {
                source.changed()
            }
            if (
                message["result"] == null &&
                    (message["method"] is String || message["error"] != null)
            ) {
                return json
            }
            current = message["id"] ?: current
            val result = Json.map(message["result"])
            if (listing != null && result[listing.field] !is List<*>) {
                throw unavailable()
            }
            val found = Message.LISTINGS.entries.filter { result[it.value.field] is List<*> }
            if (found.isEmpty()) {
                return json
            }
            val out = LinkedHashMap<String, Any?>(result)
            out.remove("nextCursor")
            if (result["cacheScope"] != null) {
                out["cacheScope"] = "private"
            }
            for (one in found) {
                val list = one.value
                val rules = if (list.field == "resources") source.load() else null
                val items = ArrayList<Any?>(Json.list(result[list.field]))
                if (found.size == 1) {
                    items.addAll(rest(one.key, list.field, result["nextCursor"]))
                }
                val kept = ArrayList<Any?>()
                for (item in items) {
                    val fields = Json.map(item)
                    val name = fields[list.key].toString()
                    val metas = ArrayList<Any?>()
                    if (rules == null) {
                        metas.add(fields["_meta"])
                    } else {
                        rules.of(list.list).filter { it.match(name) }.forEach { metas.add(it.meta) }
                    }
                    if (
                        forEveryone(metas) ||
                            (metas.isNotEmpty() &&
                                metas.all {
                                    source.mayCall(it, principal, list.list) ||
                                        unguarded(it, principal)
                                } &&
                                (principal == null ||
                                    list.method.isEmpty() ||
                                    allows(principal, list.method, name, metas)))
                    ) {
                        kept.add(item)
                    }
                }
                out[list.field] = kept
            }
            val answer = LinkedHashMap<String, Any?>(message)
            answer["result"] = out
            return Json.write(answer)
        } catch (e: RuntimeException) {
            Warnings.warn(e)
            return error(current, -32603).text()
        }
    }

    private fun rest(method: String, field: String, first: Any?): List<Any?> {
        val items = ArrayList<Any?>()
        var cursor: Any? = first
        var page = 0
        while (cursor != null) {
            if (page == MAX_PAGES) {
                throw unavailable()
            }
            val result = source.call(method, mapOf("cursor" to cursor))
            if (result[field] !is List<*>) {
                throw unavailable()
            }
            items.addAll(Json.list(result[field]))
            cursor = result["nextCursor"]
            page++
        }
        return items
    }

    private fun allows(
        principal: ZitadelPrincipal,
        method: String,
        name: String,
        metas: List<Any?>,
    ): Boolean {
        val coaz = source.coaz() ?: return true
        val mappings: List<Any?> =
            metas.map { Json.map(it)[ZitadelPolicy.COAZ_KEY] }.filter { it != null }
        if (Json.write(mappings).contains("params.arguments")) {
            return true
        }
        val key = if (method == "resources/read") "uri" else "name"
        val asked: List<ZitadelEvaluation>? =
            try {
                source.questions(
                    principal,
                    mapOf("method" to method, "params" to mapOf(key to name)),
                    mappings,
                )
            } catch (e: ZitadelAuthException) {
                if (e.code() != ZitadelErrorCode.CONFIG_INVALID) {
                    throw e
                }
                return false
            }
        if (asked == null) {
            return false
        }
        val answers = coaz.evaluate(asked)
        return answers.size == asked.size && answers.all { it.allowed }
    }

    private fun forEveryone(metas: List<Any?>): Boolean {
        val everyone = source.visibleToEveryone()
        if (source.coaz() == null && metas.any { Json.map(it)[ZitadelPolicy.COAZ_KEY] != null }) {
            return false
        }
        return try {
            val rules =
                metas
                    .map { Json.map(it) }
                    .filter { it.containsKey(ZitadelPolicy.ACCESS_KEY) }
                    .map { ZitadelPolicy.parse(it[ZitadelPolicy.ACCESS_KEY]) }
            if (rules.isEmpty()) {
                everyone
            } else {
                rules.all { it.visibleToEveryone ?: everyone }
            }
        } catch (e: ZitadelAuthException) {
            false
        }
    }

    companion object {
        /** The most pages of a list that the filter reads from the server. */
        const val MAX_PAGES = 100

        private val CRLF = Regex("\r\n?")

        private val CHANGED = Regex("notifications/(tools|prompts|resources)/list_changed")

        /**
         * The JSON-RPC error answer with the [code] and the request [id]. The message is
         * `config_invalid` for -32602 and `permission_missing` for any other code.
         */
        fun error(id: Any?, code: Int): ZitadelHttpResponse {
            val out = LinkedHashMap<String, Any?>()
            out["jsonrpc"] = "2.0"
            out["id"] = id
            out["error"] =
                mapOf(
                    "code" to code,
                    "message" to if (code == -32602) "config_invalid" else "permission_missing",
                )
            return ZitadelHttpResponse.json(200, Json.write(out))
        }

        /** The text without the byte order mark, which a client drops before it reads. */
        fun withoutMark(text: String): String =
            if (text.startsWith("\uFEFF")) text.substring(1) else text

        private fun isData(line: String): Boolean = line == "data" || line.startsWith("data:")

        private fun unguarded(meta: Any?, principal: ZitadelPrincipal?): Boolean {
            val map = Json.map(meta)
            return principal == null &&
                !map.containsKey(ZitadelPolicy.COAZ_KEY) &&
                !map.containsKey(ZitadelPolicy.ACCESS_KEY)
        }
    }
}
