package com.zitadel.auth.example

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.mcp.zitadelMcp
import com.zitadel.auth.mcp.zitadelMcpMetadata
import com.zitadel.auth.policy.ZitadelMcpEndpoint
import com.zitadel.auth.port.ZitadelHttpResponse
import io.ktor.server.engine.embeddedServer
import io.ktor.server.netty.Netty
import io.ktor.server.routing.routing
import io.modelcontextprotocol.kotlin.sdk.server.Server
import io.modelcontextprotocol.kotlin.sdk.server.ServerOptions
import io.modelcontextprotocol.kotlin.sdk.types.CallToolRequest
import io.modelcontextprotocol.kotlin.sdk.types.CallToolResult
import io.modelcontextprotocol.kotlin.sdk.types.Implementation
import io.modelcontextprotocol.kotlin.sdk.types.ServerCapabilities
import io.modelcontextprotocol.kotlin.sdk.types.TextContent
import io.modelcontextprotocol.kotlin.sdk.types.ToolSchema
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonPrimitive

private const val PORT = 3002

private const val RESOURCE = "http://localhost:3002/mcp"

private val SCOPE_READ = ZitadelScope.of("todos:read")
private val SCOPE_WRITE = ZitadelScope.of("todos:write")
private val SCOPE_DELETE = ZitadelScope.of("todos:delete")

private object Todos {
    private val lists: MutableMap<String, MutableMap<String, String>> =
        linkedMapOf<String, MutableMap<String, String>>(
            "groceries" to linkedMapOf("g1" to "Buy milk"),
            "work" to linkedMapOf("w1" to "Write the report"),
        )
    private var next = 0

    @Synchronized
    fun lines(): String =
        lists.entries
            .flatMap { (list, todos) -> todos.entries.map { (id, title) -> "$list $id $title" } }
            .joinToString("\n")

    @Synchronized
    fun add(list: String, title: String): String? {
        val todos = lists[list] ?: return null
        next += 1
        val id = "todo-$next"
        todos[id] = title
        return id
    }

    @Synchronized fun delete(list: String, id: String): Boolean = lists[list]?.remove(id) != null
}

private fun text(text: String, error: Boolean = false): CallToolResult =
    CallToolResult(content = listOf(TextContent(text = text)), isError = error)

private fun schema(arguments: List<String>): ToolSchema =
    ToolSchema(
        properties =
            buildJsonObject {
                arguments.forEach { name ->
                    put(name, buildJsonObject { put("type", JsonPrimitive("string")) })
                }
            },
        required = arguments,
    )

private fun argument(request: CallToolRequest, name: String): String =
    request.arguments?.get(name)?.jsonPrimitive?.content.orEmpty()

private fun Server.tool(
    caller: ZitadelPrincipal,
    name: String,
    description: String,
    scope: ZitadelScope?,
    arguments: List<String>,
    handler: (CallToolRequest) -> CallToolResult,
) {
    addTool(name, description, schema(arguments)) { request ->
        if (scope == null || caller.hasScope(scope)) {
            handler(request)
        } else {
            text("the token has no scope ${scope.value}", true)
        }
    }
}

private fun todoServer(caller: ZitadelPrincipal): Server {
    val server =
        Server(
            Implementation(name = "todo-demo", version = "1"),
            ServerOptions(capabilities = ServerCapabilities(tools = ServerCapabilities.Tools())),
        )
    server.tool(caller, "whoami", "Says who you are.", null, emptyList()) {
        text(caller.id.value)
    }
    server.tool(caller, "list_todos", "Lists the to-dos of all lists.", SCOPE_READ, emptyList()) {
        text(Todos.lines())
    }
    server.tool(
        caller,
        "add_todo",
        "Adds a to-do.",
        SCOPE_WRITE,
        listOf("listId", "title"),
    ) { request ->
        val id = Todos.add(argument(request, "listId"), argument(request, "title"))
        if (id == null) {
            text("there is no list ${argument(request, "listId")}", true)
        } else {
            text("added $id to ${argument(request, "listId")}")
        }
    }
    server.tool(
        caller,
        "delete_todo",
        "Deletes a to-do.",
        SCOPE_DELETE,
        listOf("listId", "todoId"),
    ) { request ->
        val list = argument(request, "listId")
        val id = argument(request, "todoId")
        if (Todos.delete(list, id)) {
            text("deleted $id from $list")
        } else {
            text("to-do $id is not in list $list", true)
        }
    }
    return server
}

fun main() {
    val auth = ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()))
    val resource = ZitadelResourceUrl.of(RESOURCE)
    val guard = auth.resource(resource).guard()
    val endpoint =
        ZitadelMcpEndpoint(
            auth,
            ZitadelMcpEndpoint.Handler { _, _ -> ZitadelHttpResponse.of(404) },
            ZitadelMcpEndpoint.options(resource)
                .scopes(listOf(SCOPE_READ, SCOPE_WRITE, SCOPE_DELETE)),
        )
    embeddedServer(Netty, port = PORT, host = "127.0.0.1") {
            zitadelMcp(auth, "/mcp", guard, listOf("localhost")) { caller -> todoServer(caller) }
            routing { zitadelMcpMetadata(endpoint, "/.well-known/oauth-protected-resource/mcp") }
        }
        .start(wait = true)
}
