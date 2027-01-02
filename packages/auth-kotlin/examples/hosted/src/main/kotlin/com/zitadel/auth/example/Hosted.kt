package com.zitadel.auth.example

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.ktor.ZitadelKtor
import com.zitadel.auth.port.ZitadelHttpRequest
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.server.application.ApplicationCall
import io.ktor.server.application.ApplicationCallPipeline
import io.ktor.server.application.call
import io.ktor.server.engine.embeddedServer
import io.ktor.server.netty.Netty
import io.ktor.server.request.path
import io.ktor.server.request.receive
import io.ktor.server.response.respondText
import io.ktor.server.routing.get
import io.ktor.server.routing.routing
import java.net.URI
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

private const val PORT = 3000

/** The request of a call for the library, with the body that the library reads. */
private fun request(call: ApplicationCall, body: ByteArray): ZitadelHttpRequest {
    val headers = LinkedHashMap<String, List<String>>()
    call.request.headers.forEach { name, values -> headers[name] = values }
    val local = call.request.local
    val url = URI.create("${local.scheme}://${local.serverHost}:${local.serverPort}${local.uri}")
    return ZitadelHttpRequest(local.method.value, url, headers, body)
}

/** Answers a page of HTML that no cache may keep. */
private suspend fun html(call: ApplicationCall, body: String) {
    call.response.headers.append(HttpHeaders.CacheControl, "no-store")
    call.respondText(body, ContentType.Text.Html)
}

/** Escapes the text that a page writes, so that a value cannot change the markup. */
private fun escape(text: String): String =
    text.replace("&", "&amp;").replace("<", "&lt;").replace("\"", "&quot;")

/**
 * The login component in the application, with the proxy of the library. The library answers the
 * proxy path of the component, and the page of the login uses the component of ZITADEL.
 */
fun main() {
    val auth = ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()))
    val routes = auth.routes()
    val middleware = auth.middleware()
    val project = escape(auth.config().projectId?.value.orEmpty())
    embeddedServer(Netty, port = PORT, host = "127.0.0.1") {
            intercept(ApplicationCallPipeline.Plugins) {
                if (routes.handles(call.request.path())) {
                    val body = call.receive<ByteArray>()
                    val response =
                        withContext(Dispatchers.IO) { routes.handle(request(call, body)) }
                    ZitadelKtor.answer(call, response)
                    finish()
                }
            }
            routing {
                get("/login") {
                    html(
                        call,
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
                        withContext(Dispatchers.IO) { middleware.open(request(call, ByteArray(0))) }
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
