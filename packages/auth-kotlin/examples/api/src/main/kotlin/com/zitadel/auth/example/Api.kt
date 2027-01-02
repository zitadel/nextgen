package com.zitadel.auth.example

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.auth.ZitadelAuthOptions
import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.dialect.ZitadelPrincipalKind
import com.zitadel.auth.dialect.ZitadelV4Dialect
import com.zitadel.auth.identifier.ZitadelAudience
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelRole
import com.zitadel.auth.identifier.ZitadelScope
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
import java.net.URI

private const val PORT = 3000

/**
 * The options of an API route. It requires the scope `orders:read`, and the given roles when there
 * are any. Users and services may call it, and a refusal has a problem body.
 */
private fun orders(project: String?, roles: List<ZitadelRole>?): ZitadelProtectedResource.Options =
    ZitadelProtectedResource.Options(
        audiences = project?.let { listOf(ZitadelAudience.of(it)) },
        tokenType = null,
        scopes = listOf(ZitadelScope.of("orders:read")),
        roles = roles,
        callers = listOf(ZitadelPrincipalKind.USER, ZitadelPrincipalKind.SERVICE),
        verifier = null,
        proofs = null,
        problemDetails = true,
    )

/** The API of the example. It takes the access tokens of ZITADEL and answers the guarded routes. */
fun main() {
    val auth =
        ZitadelAuth(
            ZitadelAuthConfig.fromEnv(System.getenv()),
            ZitadelAuthOptions.builder().dialect(ZitadelV4Dialect()).build(),
        )
    val project = System.getenv("ZITADEL_PROJECT_ID")
    val address = ZitadelResourceUrl.of(System.getenv("ZITADEL_RESOURCE_URL"))
    val api = auth.resource(address, orders(project, null))
    val admin = auth.resource(address, orders(project, listOf(ZitadelRole.of("admin"))))
    val discovery = URI.create(api.document().url()).rawPath
    embeddedServer(Netty, port = PORT, host = "127.0.0.1") {
            routing {
                get(discovery) { ZitadelKtor.answer(call, api.document().toResponse()) }
                route("/orders") {
                    install(ZitadelGuardPlugin) { guard = api.guard() }
                    get { call.respondText("{\"orders\":[]}", ContentType.Application.Json) }
                }
                route("/admin/orders") {
                    install(ZitadelGuardPlugin) { guard = admin.guard() }
                    get { call.respondText("{\"orders\":[]}", ContentType.Application.Json) }
                }
            }
        }
        .start(wait = true)
}
