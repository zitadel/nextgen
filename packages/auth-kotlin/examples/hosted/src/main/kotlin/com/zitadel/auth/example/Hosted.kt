package com.zitadel.auth.example

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.ktor.ZitadelKtor
import com.zitadel.auth.port.ZitadelHttpRequest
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
import io.ktor.server.response.respondText
import io.ktor.server.routing.get
import io.ktor.server.routing.routing
import io.ktor.utils.io.readBuffer
import java.net.URI
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.io.readByteArray

private const val PORT = 3000
private const val MAX_BODY = 1_048_576
private const val PAYLOAD_TOO_LARGE = "The request body is larger than 1 MiB.\n"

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

private suspend fun ApplicationCall.html(body: String) {
    response.headers.append(HttpHeaders.CacheControl, "no-store")
    respondText(body, ContentType.Text.Html)
}

private fun escape(text: String): String =
    text.replace("&", "&amp;").replace("<", "&lt;").replace("\"", "&quot;")

fun main() {
    val auth = ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()))
    val routes = auth.routes()
    val middleware = auth.middleware()
    val project = escape(auth.config().projectId?.value.orEmpty())
    embeddedServer(Netty, port = PORT, host = "127.0.0.1") {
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
                get("/login") {
                    call.html(
                        "<!doctype html><meta charset=\"utf-8\"><title>Sign in</title>" +
                            "<script type=\"module\" " +
                            "src=\"https://cdn.jsdelivr.net/npm/@zitadel/components\"></script>" +
                            "<zitadel-login variant=\"page\" proxy-path=\"/__nextgen\" project-id=\"" +
                            project +
                            "\"></zitadel-login>",
                    )
                }
                get("/") {
                    val opened =
                        withContext(Dispatchers.IO) {
                            middleware.open(libraryRequest(call, ByteArray(0)))
                        }
                    val refused = opened.response
                    if (refused != null) {
                        ZitadelKtor.answer(call, refused)
                    } else {
                        call.response.headers.append(HttpHeaders.CacheControl, "no-store")
                        opened.cookies.forEach {
                            call.response.headers.append(HttpHeaders.SetCookie, it)
                        }
                        val name = opened.session?.userId()?.value.orEmpty()
                        call.respondText("Hello $name\n", ContentType.Text.Plain)
                    }
                }
            }
        }
        .start(wait = true)
}
