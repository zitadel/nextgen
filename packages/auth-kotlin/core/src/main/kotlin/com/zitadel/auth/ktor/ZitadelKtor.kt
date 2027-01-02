package com.zitadel.auth.ktor

import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.guard.ZitadelGuard
import com.zitadel.auth.guard.ZitadelGuardContext
import com.zitadel.auth.guard.ZitadelGuardResult
import com.zitadel.auth.guard.ZitadelProceed
import com.zitadel.auth.guard.ZitadelRedirect
import com.zitadel.auth.guard.ZitadelRefuse
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.session.ZitadelUserSession
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.server.application.ApplicationCall
import io.ktor.server.request.PipelineRequest
import io.ktor.server.request.contentLength
import io.ktor.server.response.respond
import io.ktor.server.response.respondBytes
import io.ktor.util.AttributeKey
import io.ktor.utils.io.ByteReadChannel
import io.ktor.utils.io.InternalAPI
import io.ktor.utils.io.readBuffer
import java.net.URI
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.io.readByteArray

/** The largest body that a signed request may have, in bytes. A larger one is refused with 413. */
private const val SIGNED_BODY = 1024 * 1024

/**
 * Turns Ktor calls and responses into those of the library, and reads the caller of a call. The
 * caller is set on a call that a guard let through, and it is read with [principal] and [session]
 * in the handler of the route.
 */
object ZitadelKtor {
    /** The caller that a guard let through, kept on the call. */
    internal val PRINCIPAL = AttributeKey<ZitadelPrincipal>("com.zitadel.auth.principal")

    /** The user session that a guard let through, kept on the call. */
    internal val SESSION = AttributeKey<ZitadelUserSession>("com.zitadel.auth.session")

    /** The guard context that the guards of one call share. */
    internal val CONTEXT = AttributeKey<ZitadelGuardContext>("com.zitadel.auth.context")

    /** The body that was read for the guards of a signed call, kept for the handler. */
    internal val BODY = AttributeKey<ByteArray>("com.zitadel.auth.body")

    /** The refusal that a guard gave for the call, kept for the status handlers of the app. */
    internal val REFUSAL = AttributeKey<ZitadelRefuse>("com.zitadel.auth.refusal")

    /**
     * The signed-in caller of the call, or null when no guard of the route let a caller through.
     */
    fun principal(call: ApplicationCall): ZitadelPrincipal? = call.attributes.getOrNull(PRINCIPAL)

    /**
     * The session of the caller of the call, or null for a caller with a token, and for a call that
     * no guard let through.
     */
    fun session(call: ApplicationCall): ZitadelUserSession? = call.attributes.getOrNull(SESSION)

    /**
     * The refusal that a guard gave for the call, or null when no guard refused it. The refusal
     * names its status and its error code, so a status handler of the application can tell a
     * missing role from a missing token.
     */
    fun refusal(call: ApplicationCall): ZitadelRefuse? = call.attributes.getOrNull(REFUSAL)

    /**
     * Answers the call with the status, the headers and the body of the response. A response with
     * no body is sent as its bare status, so that a status handler of the application, such as the
     * one of the StatusPages plugin, sees the refusal. A response with a body keeps its content
     * type, and Ktor counts its length.
     */
    suspend fun answer(call: ApplicationCall, response: ZitadelHttpResponse) {
        response.headers.forEach { (name, values) ->
            if (
                !name.equals(HttpHeaders.ContentLength, ignoreCase = true) &&
                    !name.equals(HttpHeaders.ContentType, ignoreCase = true)
            ) {
                values.forEach { value -> call.response.headers.append(name, value) }
            }
        }
        val status = HttpStatusCode.fromValue(response.status)
        if (response.body.isEmpty()) {
            call.respond(status)
        } else {
            call.respondBytes(
                bytes = response.body,
                contentType = response.header(HttpHeaders.ContentType)?.let(ContentType::parse),
                status = status,
            )
        }
    }

    /**
     * Runs [guard] for the call and applies its result. A call that goes on returns null, with its
     * headers, cookies, caller and session set on it. A call that must stop returns the response
     * that answers it: a refusal, a redirect, 413 for a body over the limit of a signed request, or
     * 400 for a request target that cannot be read.
     */
    internal suspend fun check(call: ApplicationCall, guard: ZitadelGuard): ZitadelHttpResponse? {
        val signed = call.request.headers.contains("signature-input")
        val request =
            when (val read = read(call, if (signed) SIGNED_BODY else -1)) {
                is Read.Ready -> read.request
                Read.TooLarge -> return ZitadelHttpResponse.of(413)
                Read.Malformed -> return ZitadelHttpResponse.of(400)
            }
        val context = call.attributes.computeIfAbsent(CONTEXT) { ZitadelGuardContext() }
        val result =
            context.approve(guard, withContext(Dispatchers.IO) { guard.decide(request, context) })
        return settle(call, context, request, result)
    }

    /** What reading the request of a call gives: the request, or the reason it cannot be used. */
    internal sealed interface Read {
        /** The request for the library, with the whole body when the call is signed. */
        class Ready(val request: ZitadelHttpRequest) : Read

        /** The body is over the limit, and it is not read any further. */
        data object TooLarge : Read

        /** The request target is not a URI, so that the guards cannot read it. */
        data object Malformed : Read
    }

    /**
     * The request of the call for the library. A signed call has its body read when [limit] is not
     * negative. The body is read at most `limit + 1` bytes, and a body over the limit is refused
     * rather than cut short. A body within the limit is put back on the call, whole, so that the
     * handler still reads all of it.
     */
    @OptIn(InternalAPI::class)
    internal suspend fun read(call: ApplicationCall, limit: Int): Read {
        val headers = LinkedHashMap<String, List<String>>()
        call.request.headers.forEach { name, values -> headers[name] = values }
        val target = address(call) ?: return Read.Malformed
        val body =
            if (limit < 0) {
                null
            } else {
                body(call, limit) ?: return Read.TooLarge
            }
        return Read.Ready(
            ZitadelHttpRequest(call.request.local.method.value, target, headers, body),
        )
    }

    /** The whole body of a signed call, or null when it is over [limit] bytes. */
    @OptIn(InternalAPI::class)
    private suspend fun body(call: ApplicationCall, limit: Int): ByteArray? {
        call.attributes.getOrNull(BODY)?.let {
            return it
        }
        if ((call.request.contentLength() ?: 0L) > limit) {
            return null
        }
        val bytes = call.request.receiveChannel().readBuffer(limit + 1L).readByteArray()
        if (bytes.size > limit) {
            return null
        }
        val request = call.request as? PipelineRequest ?: throw IllegalStateException("no pipeline")
        call.attributes.put(BODY, bytes)
        request.setReceiveChannel(ByteReadChannel(bytes))
        return bytes
    }

    /**
     * The whole call as an address, with the scheme, the host and the port of the connection, and
     * the path and the query as they were sent. Null when the path or the query is not a URI.
     */
    private fun address(call: ApplicationCall): URI? {
        val origin = call.request.local
        val host =
            if (origin.serverHost.contains(':') && !origin.serverHost.startsWith("[")) {
                "[${origin.serverHost}]"
            } else {
                origin.serverHost
            }
        val standard =
            (origin.scheme == "https" && origin.serverPort == 443) ||
                (origin.scheme == "http" && origin.serverPort == 80)
        val port = if (standard) "" else ":${origin.serverPort}"
        return try {
            URI.create("${origin.scheme}://$host$port${origin.uri}")
        } catch (_: IllegalArgumentException) {
            null
        }
    }

    /**
     * Applies the result of a guard to the call. A proceed keeps its headers, its cookies and its
     * caller on the call and returns null. A redirect or a refusal is returned to be answered.
     */
    private fun settle(
        call: ApplicationCall,
        context: ZitadelGuardContext,
        request: ZitadelHttpRequest,
        result: ZitadelGuardResult,
    ): ZitadelHttpResponse? {
        val cookies = context.cookies(request)
        return when (result) {
            is ZitadelProceed -> {
                result.headers.forEach { (name, value) ->
                    if (!call.response.headers.contains(name)) {
                        call.response.headers.append(name, value)
                    }
                }
                val sent = call.response.headers.values(HttpHeaders.SetCookie)
                cookies
                    .filter { !sent.contains(it) }
                    .forEach { call.response.headers.append(HttpHeaders.SetCookie, it) }
                result.principal?.let { call.attributes.put(PRINCIPAL, it) }
                result.session?.let { call.attributes.put(SESSION, it) }
                null
            }
            is ZitadelRedirect -> {
                val secured = ZitadelGuardContext.secured(request, result.cookies)
                val response =
                    ZitadelHttpResponse.redirect(result.location)
                        .withHeader(HttpHeaders.CacheControl, "no-store")
                withCookies(response, cookies + secured)
            }
            is ZitadelRefuse -> {
                call.attributes.put(REFUSAL, result)
                withCookies(result.toResponse(), cookies)
            }
        }
    }

    /**
     * Adds the cookies to the response, and keeps the response out of shared caches when there are
     * any. A response without cookies is returned as it is.
     */
    private fun withCookies(
        response: ZitadelHttpResponse,
        cookies: List<String>,
    ): ZitadelHttpResponse {
        if (cookies.isEmpty()) {
            return response
        }
        var out = response.withHeader(HttpHeaders.CacheControl, "private, no-store")
        for (cookie in cookies) {
            out = out.addHeader(HttpHeaders.SetCookie, cookie)
        }
        return out
    }
}
