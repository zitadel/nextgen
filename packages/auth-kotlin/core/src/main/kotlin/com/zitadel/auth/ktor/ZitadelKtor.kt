package com.zitadel.auth.ktor

import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.guard.ZitadelGuardContext
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.session.ZitadelUserSession
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.server.application.ApplicationCall
import io.ktor.server.application.PipelineCall
import io.ktor.server.response.respondBytes
import io.ktor.util.AttributeKey
import io.ktor.utils.io.ByteReadChannel
import io.ktor.utils.io.InternalAPI
import io.ktor.utils.io.readBuffer
import java.net.URI
import kotlinx.io.readByteArray

/**
 * Turns Ktor calls and responses into those of the library, and reads the caller of a call. The
 * caller is set by [ZitadelGuardPlugin] on a call that a guard let through, and it is read with
 * [principal] and [session] in the handler of the route.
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
     * The request of the call for the library. The body is read only when [limit] is not negative,
     * at most `limit + 1` bytes, so that a body over the limit is still seen as too large. The call
     * then receives the same bytes again, so that the handler can still read the body.
     */
    @OptIn(InternalAPI::class)
    internal suspend fun request(call: PipelineCall, limit: Int): ZitadelHttpRequest {
        val headers = LinkedHashMap<String, List<String>>()
        call.request.headers.forEach { name, values -> headers[name] = values }
        val body =
            if (limit < 0) null
            else
                call.attributes.getOrNull(BODY)
                    ?: call.request.receiveChannel().readBuffer(limit + 1L).readByteArray().also {
                        call.attributes.put(BODY, it)
                        call.request.setReceiveChannel(ByteReadChannel(it))
                    }
        return ZitadelHttpRequest(call.request.local.method.value, address(call), headers, body)
    }

    /**
     * The whole call as an address, with the scheme, the host and the port of the connection, and
     * the path and the query as they were sent.
     */
    private fun address(call: ApplicationCall): URI {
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
        return URI.create("${origin.scheme}://$host$port${origin.uri}")
    }

    /**
     * Answers the call with the status, the headers and the body of the response. The length is
     * counted by Ktor, and the content type is passed on as the content type of the body.
     */
    internal suspend fun answer(call: ApplicationCall, response: ZitadelHttpResponse) {
        response.headers.forEach { (name, values) ->
            if (
                !name.equals(HttpHeaders.ContentLength, ignoreCase = true) &&
                    !name.equals(HttpHeaders.ContentType, ignoreCase = true)
            ) {
                values.forEach { value -> call.response.headers.append(name, value) }
            }
        }
        call.respondBytes(
            bytes = response.body,
            contentType = response.header(HttpHeaders.ContentType)?.let(ContentType::parse),
            status = HttpStatusCode.fromValue(response.status),
        )
    }
}
