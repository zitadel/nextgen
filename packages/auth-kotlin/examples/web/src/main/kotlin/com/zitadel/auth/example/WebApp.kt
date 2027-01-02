package com.zitadel.auth.example

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.auth.ZitadelAuthOptions
import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.guard.ZitadelGuard
import com.zitadel.auth.guard.ZitadelGuardContext
import com.zitadel.auth.guard.ZitadelProceed
import com.zitadel.auth.guard.ZitadelRedirect
import com.zitadel.auth.guard.ZitadelRefuse
import com.zitadel.auth.identifier.ZitadelAudience
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelRole
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.ktor.ZitadelKtor
import com.zitadel.auth.mcp.zitadelMcp
import com.zitadel.auth.mcp.zitadelMcpMetadata
import com.zitadel.auth.policy.ZitadelMcpEndpoint
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.resource.ZitadelProtectedResource
import com.zitadel.auth.session.ZitadelMemoryStore
import com.zitadel.auth.session.ZitadelStoredSession
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.server.application.ApplicationCall
import io.ktor.server.application.ApplicationCallPipeline
import io.ktor.server.application.call
import io.ktor.server.engine.embeddedServer
import io.ktor.server.netty.Netty
import io.ktor.server.request.contentLength
import io.ktor.server.request.path
import io.ktor.server.response.respondRedirect
import io.ktor.server.response.respondText
import io.ktor.server.routing.get
import io.ktor.server.routing.routing
import io.ktor.utils.io.readBuffer
import io.modelcontextprotocol.kotlin.sdk.server.Server
import io.modelcontextprotocol.kotlin.sdk.server.ServerOptions
import io.modelcontextprotocol.kotlin.sdk.types.CallToolResult
import io.modelcontextprotocol.kotlin.sdk.types.Implementation
import io.modelcontextprotocol.kotlin.sdk.types.ServerCapabilities
import io.modelcontextprotocol.kotlin.sdk.types.TextContent
import io.modelcontextprotocol.kotlin.sdk.types.ToolSchema
import java.net.URI
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.io.readByteArray
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

private const val DEFAULT_ORIGIN = "http://localhost:3000"
private const val DEFAULT_PORT = 3000
private const val MAX_BODY = 1_048_576
private const val PAYLOAD_TOO_LARGE = "The request body is larger than 1 MiB.\n"
private const val SIGN_OUT =
    "<form method=\"post\" action=\"/auth/logout\"><button type=\"submit\">Sign out</button></form>"
private const val TODO_LINES = "Write the report\nReview the pull request"

private val TODO_READ = ZitadelScope.of("todos:read")

private fun libraryRequest(call: ApplicationCall, body: ByteArray): ZitadelHttpRequest {
    val headers = LinkedHashMap<String, List<String>>()
    call.request.headers.forEach { name, values -> headers[name] = values }
    val local = call.request.local
    val url = URI.create("${local.scheme}://${local.serverHost}:${local.serverPort}${local.uri}")
    return ZitadelHttpRequest(local.method.value, url, headers, body)
}

private suspend fun ApplicationCall.readBody(): ByteArray? {
    if ((request.contentLength() ?: 0L) > MAX_BODY) {
        return null
    }
    return request.receiveChannel().readBuffer(MAX_BODY + 1L).readByteArray().takeIf {
        it.size <= MAX_BODY
    }
}

private fun escape(text: String): String =
    text.replace("&", "&amp;").replace("<", "&lt;").replace("\"", "&quot;")

private fun ZitadelPrincipal?.name(): String = this?.id?.value.orEmpty()

private fun options(
    audience: ZitadelAudience,
    scopes: List<ZitadelScope>?,
    roles: List<ZitadelRole>?,
): ZitadelProtectedResource.Options =
    ZitadelProtectedResource.Options(
        audiences = listOf(audience),
        tokenType = null,
        scopes = scopes,
        roles = roles,
        callers = null,
        verifier = null,
        proofs = null,
        problemDetails = false,
    )

private suspend fun ApplicationCall.page(status: HttpStatusCode, title: String, body: String) {
    respondText(
        "<!doctype html>\n<meta charset=\"utf-8\">\n<title>${escape(title)}</title>\n" +
            "<h1>${escape(title)}</h1>\n$body\n",
        ContentType.Text.Html,
        status,
    )
}

private fun refusalMessage(status: Int): String =
    when (status) {
        401 -> "Send a valid bearer token to use this route."
        403 -> "Your token does not have the scope or role that this route needs."
        else -> "The server could not check your access. Try again later."
    }

private suspend fun ApplicationCall.refused(refusal: ZitadelRefuse) {
    refusal.headers.forEach { (name, values) ->
        values.forEach { response.headers.append(name, it) }
    }
    val status = HttpStatusCode.fromValue(refusal.status)
    val message = refusalMessage(refusal.status)
    if (request.path().startsWith("/api/")) {
        respondText(
            "{\"status\": ${refusal.status}, \"message\": \"$message\"}",
            ContentType.Application.Json,
            status,
        )
    } else {
        page(
            status,
            status.description,
            "<p>${escape(message)}</p>\n<p><a href=\"/\">Back to the start</a></p>",
        )
    }
}

private suspend fun ApplicationCall.protect(
    guard: ZitadelGuard,
    handle: suspend ApplicationCall.(ZitadelPrincipal?) -> Unit,
) {
    val read = libraryRequest(this, ByteArray(0))
    val context = ZitadelGuardContext()
    val result = context.approve(guard, withContext(Dispatchers.IO) { guard.decide(read, context) })
    context.cookies(read).forEach { response.headers.append(HttpHeaders.SetCookie, it) }
    when (result) {
        is ZitadelProceed -> {
            result.headers.forEach { (name, value) -> response.headers.append(name, value) }
            this.handle(result.principal)
        }
        is ZitadelRedirect -> {
            ZitadelGuardContext.secured(read, result.cookies).forEach {
                response.headers.append(HttpHeaders.SetCookie, it)
            }
            response.headers.append(HttpHeaders.CacheControl, "no-store")
            respondRedirect(result.location, permanent = false)
        }
        is ZitadelRefuse -> refused(result)
    }
}

private fun todosBody(caller: String): String = buildJsonObject {
    put("caller", caller)
    put(
        "todos",
        JsonArray(
            listOf(JsonPrimitive("Write the report"), JsonPrimitive("Review the pull request")),
        ),
    )
}
    .toString()

private fun adminBody(caller: String): String = buildJsonObject {
    put("caller", caller)
    put("role", "admin")
}
    .toString()

private fun noArguments(): ToolSchema =
    ToolSchema(properties = buildJsonObject {}, required = emptyList())

private fun text(text: String, error: Boolean = false): CallToolResult =
    CallToolResult(content = listOf(TextContent(text = text)), isError = error)

private fun todoServer(caller: ZitadelPrincipal): Server {
    val server =
        Server(
            Implementation(name = "todo-demo", version = "1"),
            ServerOptions(capabilities = ServerCapabilities(tools = ServerCapabilities.Tools())),
        )
    server.addTool("whoami", "Says who you are.", noArguments()) { _ -> text(caller.id.value) }
    server.addTool("list_todos", "Lists the to-dos.", noArguments()) { _ ->
        if (caller.hasScope(TODO_READ)) {
            text(TODO_LINES)
        } else {
            text("the token has no scope ${TODO_READ.value}", true)
        }
    }
    return server
}

fun main() {
    val env = System.getenv()
    val config = ZitadelAuthConfig.fromEnv(env)
    val sessions =
        ZitadelStoredSession(
            ZitadelMemoryStore(),
            ZitadelSealer(config.secrets),
            checkNotNull(config.lifetime),
            ZitadelClock.SYSTEM,
            config.redirectUrl?.startsWith("https:") == true,
        )
    val auth = ZitadelAuth(config, ZitadelAuthOptions.builder().sessionSource(sessions).build())
    val routes = auth.routes()
    val origin = env["APP_ORIGIN"]?.takeIf { it.isNotEmpty() } ?: DEFAULT_ORIGIN
    val port = URI.create(origin).port.takeIf { it > 0 } ?: DEFAULT_PORT
    val audience = ZitadelAudience.of(config.requireClientId().value)
    val apiAddress = ZitadelResourceUrl.of("$origin/api")
    val todos = auth.resource(apiAddress, options(audience, listOf(TODO_READ), null))
    val admin = auth.resource(apiAddress, options(audience, null, listOf(ZitadelRole.of("admin"))))
    val reports = auth.guards().role(ZitadelRole.of("admin"))
    val mcpAddress = ZitadelResourceUrl.of("$origin/mcp")
    val mcp = auth.resource(mcpAddress, options(audience, null, null))
    val endpoint =
        ZitadelMcpEndpoint(
            auth,
            ZitadelMcpEndpoint.Handler { _, _ -> ZitadelHttpResponse.of(404) },
            ZitadelMcpEndpoint.options(mcpAddress)
                .audiences(listOf(audience))
                .scopes(listOf(TODO_READ)),
        )
    embeddedServer(Netty, port = port, host = "127.0.0.1") {
            zitadelMcp(auth, "/mcp", mcp.guard(), listOf("localhost")) { caller ->
                todoServer(caller)
            }
            intercept(ApplicationCallPipeline.Plugins) {
                if (routes.handles(call.request.path())) {
                    val body = call.readBody()
                    if (body == null) {
                        call.respondText(PAYLOAD_TOO_LARGE, status = HttpStatusCode.PayloadTooLarge)
                    } else {
                        val response =
                            withContext(Dispatchers.IO) {
                                routes.handle(libraryRequest(call, body))
                            }
                        ZitadelKtor.answer(call, response)
                    }
                    finish()
                }
            }
            routing {
                get("/") {
                    call.protect(auth.guards().login()) { caller ->
                        page(
                            HttpStatusCode.OK,
                            "Signed in",
                            "<p>Hello ${escape(caller.name())}.</p>\n$SIGN_OUT",
                        )
                    }
                }
                get("/api/todos") {
                    call.protect(todos.guard()) { caller ->
                        respondText(todosBody(caller.name()), ContentType.Application.Json)
                    }
                }
                get("/api/admin") {
                    call.protect(admin.guard()) { caller ->
                        respondText(adminBody(caller.name()), ContentType.Application.Json)
                    }
                }
                get("/reports") {
                    call.protect(reports) { caller ->
                        page(
                            HttpStatusCode.OK,
                            "Reports",
                            "<p>Reports for ${escape(caller.name())}.</p>",
                        )
                    }
                }
                get("/.well-known/oauth-protected-resource/api") {
                    ZitadelKtor.answer(call, todos.document().toResponse())
                }
                zitadelMcpMetadata(endpoint, "/.well-known/oauth-protected-resource/mcp")
            }
        }
        .start(wait = true)
}
