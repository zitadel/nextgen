package com.zitadel.auth.mcp

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.guard.ZitadelGuard
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.ktor.ZitadelGuardPlugin
import com.zitadel.auth.ktor.ZitadelKtor
import com.zitadel.auth.policy.ZitadelMcpEndpoint
import com.zitadel.auth.port.ZitadelHttpResponse
import io.ktor.server.application.Application
import io.ktor.server.application.createRouteScopedPlugin
import io.ktor.server.application.install
import io.ktor.server.routing.Route
import io.ktor.server.routing.get
import io.ktor.server.routing.route
import io.ktor.server.routing.routing
import io.modelcontextprotocol.kotlin.sdk.server.Server
import io.modelcontextprotocol.kotlin.sdk.server.mcpStreamableHttp
import java.util.HexFormat

/** The header of the MCP streamable HTTP transport that names its session. */
private const val SESSION_HEADER = "Mcp-Session-Id"

/** How long a session stays bound to its creator, in seconds. It matches the Java library. */
private const val SESSION_SECONDS = 24L * 60 * 60

/** The prefix of the cache keys of sessions. It matches the Java and Kotlin endpoint. */
private const val SESSION_PREFIX = "zitadel:mcp:session:"

/** The most sessions that one owner keeps. The oldest of the owner is closed at the limit. */
private const val MAX_SESSIONS_PER_OWNER = 100

/** The configuration of [SessionOwnership]. */
private class OwnershipConfig {
    var auth: ZitadelAuth? = null
}

/**
 * The sessions of each owner, oldest first, so that an owner at its limit closes its own oldest
 * session. A closed session belongs to nobody, so a call that names it is answered with 404.
 */
private class SessionsByOwner(private val auth: ZitadelAuth) {
    private val sessions = HashMap<String, ArrayDeque<String>>()

    /**
     * Records a session that [owner] has just been given, and closes the owner's oldest at the
     * limit.
     */
    @Synchronized
    fun bind(owner: String, key: String) {
        val owned = sessions.getOrPut(owner) { ArrayDeque() }
        owned.addLast(key)
        while (owned.size > MAX_SESSIONS_PER_OWNER) {
            auth.services().cache.put(owned.removeFirst(), "closed", SESSION_SECONDS)
        }
    }
}

/**
 * Binds each MCP session to the principal that created it. A call that names a session with no
 * owner, or with the owner of another caller or of other rights, is answered with 404, and a
 * session is never adopted by a caller. A session is bound when the transport sends its
 * Mcp-Session-Id back, and the binding lasts [SESSION_SECONDS], which each use of the session
 * renews.
 */
private val SessionOwnership =
    createRouteScopedPlugin(
        name = "ZitadelMcpSessionOwnership",
        createConfiguration = ::OwnershipConfig,
    ) {
        val auth = pluginConfig.auth ?: throw ZitadelAuthException.config("auth")
        val owners = SessionsByOwner(auth)
        onCall { call ->
            val session = call.request.headers[SESSION_HEADER] ?: return@onCall
            val caller = ZitadelKtor.principal(call) ?: return@onCall
            val key = sessionKey(session)
            val owner = auth.services().cache.get(key)
            if (owner == null || owner != ownerOf(caller)) {
                ZitadelKtor.answer(call, ZitadelHttpResponse.of(404))
            } else {
                auth.services().cache.put(key, owner, SESSION_SECONDS)
            }
        }
        onCallRespond { call ->
            val session = call.response.headers[SESSION_HEADER] ?: return@onCallRespond
            val caller = ZitadelKtor.principal(call) ?: return@onCallRespond
            val key = sessionKey(session)
            if (auth.services().cache.get(key) == null) {
                val owner = ownerOf(caller)
                auth.services().cache.put(key, owner, SESSION_SECONDS)
                owners.bind(owner, key)
            }
        }
    }

/**
 * Serves a Kotlin MCP server over streamable HTTP at [path], for the callers that [guard] lets
 * through. The guard answers a caller without a token with 401, and a caller without the right with
 * 403, before the transport sees the request.
 *
 * [server] builds the server of each new session from the principal that created it, so that a tool
 * handler can close over the caller and enforce a rule with it. A session belongs to its creator: a
 * call that names it with another caller's token gets 404.
 *
 * [allowedHosts] are the Host headers that the transport accepts, as its DNS rebinding protection
 * requires. Null keeps the transport's own list, which is for localhost.
 *
 * This is not the whole of [ZitadelMcpEndpoint]: tool lists are not filtered, and the rules of the
 * endpoint, the proofs and the event streams are not applied. See the README.
 */
fun Application.zitadelMcp(
    auth: ZitadelAuth,
    path: String,
    guard: ZitadelGuard,
    allowedHosts: List<String>? = null,
    server: (ZitadelPrincipal) -> Server,
) {
    routing {
        route(path) {
            install(ZitadelGuardPlugin) { this.guard = guard }
            install(SessionOwnership) { this.auth = auth }
        }
    }
    mcpStreamableHttp(path = path, allowedHosts = allowedHosts) {
        val caller = ZitadelKtor.principal(call) ?: throw IllegalStateException("no caller")
        server(caller)
    }
}

/**
 * Serves the protected resource metadata of the MCP server at [path], from [endpoint]. The app
 * serves it, so that a client can find the authorization server of the server.
 */
fun Route.zitadelMcpMetadata(endpoint: ZitadelMcpEndpoint, path: String) {
    get(path) { ZitadelKtor.answer(call, endpoint.metadata()) }
}

/** The key of the cache entry of the MCP session [session]. */
private fun sessionKey(session: String): String =
    SESSION_PREFIX + HexFormat.of().formatHex(Bytes.sha256(Bytes.utf8(session)))

/**
 * Who owns a session: the kind, the issuer, the client, the ID, the team, the roles and the scopes
 * of its creator. A token with other rights than the ones that opened the session owns nothing.
 */
private fun ownerOf(principal: ZitadelPrincipal): String {
    val claims = principal.claims
    val client = claims.text("client_id") ?: claims.text("azp")
    val roles = principal.roles().map { it.value }.sorted()
    val scopes = principal.scopes.map { it.value }.sorted()
    return Json.write(
        listOf(
            principal.kind.wire(),
            claims.text("iss"),
            client,
            principal.id.value,
            principal.team?.value,
            roles,
            scopes,
        ),
    )
}
