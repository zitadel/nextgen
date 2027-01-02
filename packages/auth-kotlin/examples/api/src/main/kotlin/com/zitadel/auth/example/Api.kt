package com.zitadel.auth.example

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.identifier.ZitadelAudience
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelRole
import com.zitadel.auth.ktor.ZitadelGuardPlugin
import com.zitadel.auth.ktor.ZitadelKtor
import com.zitadel.auth.resource.ZitadelProtectedResource
import io.ktor.http.ContentType
import io.ktor.server.application.call
import io.ktor.server.application.install
import io.ktor.server.engine.embeddedServer
import io.ktor.server.netty.Netty
import io.ktor.server.response.respondText
import io.ktor.server.routing.get
import io.ktor.server.routing.route
import io.ktor.server.routing.routing

private const val PORT = 3001
private const val RESOURCE = "http://localhost:3001"

fun main() {
    val auth = ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()))
    val audiences =
        System.getenv("API_AUDIENCE")
            ?.takeIf { it.isNotEmpty() }
            ?.let { listOf(ZitadelAudience.of(it)) }
    val api =
        auth.resource(
            ZitadelResourceUrl.of(RESOURCE),
            ZitadelProtectedResource.Options(
                audiences = audiences,
                tokenType = null,
                scopes = null,
                roles = listOf(ZitadelRole.of("admin")),
                callers = null,
                verifier = null,
                proofs = null,
                problemDetails = false,
            ),
        )
    embeddedServer(Netty, port = PORT, host = "127.0.0.1") {
            routing {
                get("/.well-known/oauth-protected-resource") {
                    ZitadelKtor.answer(call, api.document().toResponse())
                }
                route("/orders") {
                    install(ZitadelGuardPlugin) { guard = api.guard() }
                    get {
                        val caller = ZitadelKtor.principal(call)?.id?.value.orEmpty()
                        call.respondText("Orders of $caller\n", ContentType.Text.Plain)
                    }
                }
            }
        }
        .start(wait = true)
}
