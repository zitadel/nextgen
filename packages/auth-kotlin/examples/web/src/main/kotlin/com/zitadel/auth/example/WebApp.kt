package com.zitadel.auth.example

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.identifier.ZitadelRole
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.ktor.ZitadelGuardPlugin
import com.zitadel.auth.ktor.ZitadelKtor
import com.zitadel.auth.port.ZitadelHttpRequest
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.server.application.ApplicationCall
import io.ktor.server.application.ApplicationCallPipeline
import io.ktor.server.application.call
import io.ktor.server.application.install
import io.ktor.server.engine.embeddedServer
import io.ktor.server.netty.Netty
import io.ktor.server.request.path
import io.ktor.server.request.receive
import io.ktor.server.response.respondText
import io.ktor.server.routing.get
import io.ktor.server.routing.route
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

/** Escapes the text that a page writes, so that a name cannot change the markup. */
private fun escape(text: String): String =
    text.replace("&", "&amp;").replace("<", "&lt;").replace("\"", "&quot;")

/**
 * A web application with login, a protected page, an admin page and a report page. The routes of
 * the library under /auth answer the login and the logout, and each page has its own guard.
 */
fun main() {
    val auth = ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()))
    val routes = auth.routes()
    val middleware = auth.middleware()
    val admin = ZitadelRole.of("admin")
    val reports = ZitadelScope.of("reports:read")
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
                get("/") {
                    val opened =
                        withContext(Dispatchers.IO) { middleware.open(request(call, ByteArray(0))) }
                    val refused = opened.response
                    if (refused != null) {
                        ZitadelKtor.answer(call, refused)
                    } else {
                        opened.cookies.forEach {
                            call.response.headers.append(HttpHeaders.SetCookie, it)
                        }
                        val link =
                            if (opened.session != null) {
                                "<p>You are logged in. <a href=\"/profile\">Profile</a></p>"
                            } else {
                                "<p><a href=\"/auth/login?return_to=/profile\">Log in</a></p>"
                            }
                        html(call, link)
                    }
                }
                route("/profile") {
                    install(ZitadelGuardPlugin) { guard = auth.guards().login() }
                    get {
                        val id = escape(ZitadelKtor.principal(call)?.id?.value.orEmpty())
                        html(
                            call,
                            "<p>User $id</p><p><a href=\"/admin\">Admin</a></p>" +
                                "<form method=\"post\" action=\"/auth/logout\">" +
                                "<button>Log out</button></form>",
                        )
                    }
                }
                route("/admin") {
                    install(ZitadelGuardPlugin) { guard = auth.guards().role(admin) }
                    get { html(call, "<p>You are an admin.</p>") }
                }
                route("/reports") {
                    install(ZitadelGuardPlugin) { guard = auth.guards().scope(reports) }
                    get {
                        val id = escape(ZitadelKtor.principal(call)?.id?.value.orEmpty())
                        html(call, "<p>Reports for $id.</p>")
                    }
                }
            }
        }
        .start(wait = true)
}
