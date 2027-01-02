package com.zitadel.auth.ktor

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.auth.ZitadelAuthOptions
import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.dialect.ZitadelExpectation
import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.guard.ZitadelGuard
import com.zitadel.auth.guard.ZitadelProceed
import com.zitadel.auth.guard.ZitadelRefuse
import com.zitadel.auth.guard.ZitadelRejectOptions
import com.zitadel.auth.identifier.ZitadelAudience
import com.zitadel.auth.identifier.ZitadelIssuer
import com.zitadel.auth.identifier.ZitadelRole
import com.zitadel.auth.testkit.ZitadelFakeIssuer
import com.zitadel.auth.testkit.ZitadelFakeUser
import com.zitadel.auth.testkit.ZitadelFixedClock
import io.ktor.client.request.bearerAuth
import io.ktor.client.request.get
import io.ktor.client.request.header
import io.ktor.client.request.post
import io.ktor.client.request.setBody
import io.ktor.client.request.url
import io.ktor.client.statement.bodyAsText
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import io.ktor.server.application.call
import io.ktor.server.application.install
import io.ktor.server.auth.Authentication
import io.ktor.server.auth.authenticate
import io.ktor.server.auth.principal
import io.ktor.server.request.receiveText
import io.ktor.server.response.respondText
import io.ktor.server.routing.get
import io.ktor.server.routing.method
import io.ktor.server.routing.post
import io.ktor.server.routing.route
import io.ktor.server.routing.routing
import io.ktor.server.testing.testApplication
import java.util.concurrent.atomic.AtomicBoolean
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

private const val AUDIENCE = "https://app.example.com/api"

private val ADA = ZitadelFakeUser("ada", "t", listOf("admin"), emptyList(), false, false)

private val BOB = ZitadelFakeUser("bob", "t", emptyList(), emptyList(), false, false)

private class Fixture {
    val clock = ZitadelFixedClock(1_800_000_000L)
    val issuer = ZitadelFakeIssuer("https://zitadel.example.com", clock)
    val auth =
        ZitadelAuth(
            ZitadelAuthConfig.builder()
                .issuer(issuer.issuer())
                .clientId("app")
                .redirectUrl("https://app.example.com/auth/callback")
                .secrets(ZitadelFakeUser.TEST_SECRET)
                .lifetime(3600, 86_400)
                .build(),
            ZitadelAuthOptions.builder().http(issuer).clock(clock).build(),
        )
    val api =
        ZitadelRejectOptions.of(
            ZitadelExpectation(ZitadelIssuer.of(issuer.issuer()), ZitadelAudience.of(AUDIENCE)),
        )
    val admin = ZitadelRole.of("admin")

    fun bearer(user: ZitadelFakeUser): String = "Bearer " + issuer.token(user, AUDIENCE)
}

class KtorTest {
    @Test
    fun noTokenIsRefusedWith401AndTheHandlerDoesNotRun() = testApplication {
        val fixture = Fixture()
        val reached = AtomicBoolean(false)
        application {
            routing {
                route("/admin") {
                    install(ZitadelGuardPlugin) {
                        guard = fixture.auth.guards().role(fixture.admin, fixture.api, null)
                    }
                    get {
                        reached.set(true)
                        call.respondText("ok")
                    }
                }
            }
        }
        val response = client.get("/admin")
        assertEquals(HttpStatusCode.Unauthorized, response.status)
        assertNotNull(response.headers[HttpHeaders.WWWAuthenticate])
        assertFalse(reached.get())
    }

    @Test
    fun tokenWithoutTheRoleIsRefusedWith403AndTheHandlerDoesNotRun() = testApplication {
        val fixture = Fixture()
        val reached = AtomicBoolean(false)
        application {
            routing {
                route("/admin") {
                    install(ZitadelGuardPlugin) {
                        guard = fixture.auth.guards().role(fixture.admin, fixture.api, null)
                    }
                    get {
                        reached.set(true)
                        call.respondText("ok")
                    }
                }
            }
        }
        val response =
            client.get("/admin") { header(HttpHeaders.Authorization, fixture.bearer(BOB)) }
        assertEquals(HttpStatusCode.Forbidden, response.status)
        assertFalse(reached.get())
    }

    @Test
    fun tokenWithTheRoleReachesTheHandlerWithItsCaller() = testApplication {
        val fixture = Fixture()
        application {
            routing {
                route("/admin") {
                    install(ZitadelGuardPlugin) {
                        guard = fixture.auth.guards().role(fixture.admin, fixture.api, null)
                    }
                    get {
                        val caller = ZitadelKtor.principal(call)?.id?.value ?: "nobody"
                        call.respondText(caller)
                    }
                }
            }
        }
        val response = client.get("/admin") { bearerAuth(fixture.issuer.token(ADA, AUDIENCE)) }
        assertEquals(HttpStatusCode.OK, response.status)
        assertEquals("ada", response.bodyAsText())
    }

    @Test
    fun problemDetailsAreSentAsProblemJson() = testApplication {
        val fixture = Fixture()
        application {
            routing {
                route("/api") {
                    install(ZitadelGuardPlugin) {
                        guard =
                            fixture.auth
                                .guards()
                                .reject(
                                    ZitadelRejectOptions(
                                        null,
                                        fixture.api.expectation,
                                        null,
                                        null,
                                        true,
                                    ),
                                )
                    }
                    get { call.respondText("ok") }
                }
            }
        }
        val response = client.get("/api")
        assertEquals(HttpStatusCode.Unauthorized, response.status)
        assertTrue(
            response.headers[HttpHeaders.ContentType]
                .orEmpty()
                .startsWith("application/problem+json"),
        )
    }

    @Test
    fun outerGuardRefusesWhenTheInnerGuardWouldProceed() = testApplication {
        val fixture = Fixture()
        application {
            routing {
                route("/outer") {
                    install(ZitadelGuardPlugin) {
                        guard = fixture.auth.guards().role(fixture.admin, fixture.api, null)
                    }
                    route("/inner") {
                        install(ZitadelGuardPlugin) {
                            guard = fixture.auth.guards().reject(fixture.api)
                        }
                        get { call.respondText("ok") }
                    }
                }
            }
        }
        val response =
            client.get("/outer/inner") { header(HttpHeaders.Authorization, fixture.bearer(BOB)) }
        assertEquals(HttpStatusCode.Forbidden, response.status)
    }

    @Test
    fun innerGuardRefusesWhenTheOuterGuardProceeds() = testApplication {
        val fixture = Fixture()
        application {
            routing {
                route("/outer") {
                    install(ZitadelGuardPlugin) {
                        guard = fixture.auth.guards().reject(fixture.api)
                    }
                    route("/inner") {
                        install(ZitadelGuardPlugin) {
                            guard = fixture.auth.guards().role(fixture.admin, fixture.api, null)
                        }
                        get { call.respondText("ok") }
                    }
                }
            }
        }
        val response =
            client.get("/outer/inner") { header(HttpHeaders.Authorization, fixture.bearer(BOB)) }
        assertEquals(HttpStatusCode.Forbidden, response.status)
    }

    @Test
    fun guardsOfBothRoutesLetAdaThrough() = testApplication {
        val fixture = Fixture()
        application {
            routing {
                route("/outer") {
                    install(ZitadelGuardPlugin) {
                        guard = fixture.auth.guards().reject(fixture.api)
                    }
                    route("/inner") {
                        install(ZitadelGuardPlugin) {
                            guard = fixture.auth.guards().role(fixture.admin, fixture.api, null)
                        }
                        get { call.respondText("ok") }
                    }
                }
            }
        }
        val response =
            client.get("/outer/inner") { header(HttpHeaders.Authorization, fixture.bearer(ADA)) }
        assertEquals(HttpStatusCode.OK, response.status)
    }

    @Test
    fun signedBodyIsStillReceivedByTheHandler() = testApplication {
        val fixture = Fixture()
        application {
            routing {
                route("/echo") {
                    install(ZitadelGuardPlugin) {
                        guard = fixture.auth.guards().reject(fixture.api)
                    }
                    post { call.respondText(call.receiveText()) }
                }
            }
        }
        val response =
            client.post("/echo") {
                header(HttpHeaders.Authorization, fixture.bearer(ADA))
                header("signature-input", "sig1=()")
                setBody("hello")
            }
        assertEquals(HttpStatusCode.OK, response.status)
        assertEquals("hello", response.bodyAsText())
    }

    @Test
    fun loginGuardRedirectsABrowserWithoutASession() = testApplication {
        val fixture = Fixture()
        application {
            routing {
                route("/page") {
                    install(ZitadelGuardPlugin) {
                        guard = fixture.auth.guards().login()
                    }
                    get { call.respondText("ok") }
                }
            }
        }
        val response = createClient {
            followRedirects = false
        }
            .get("/page") {
                header(HttpHeaders.Accept, "text/html")
            }
        assertEquals(HttpStatusCode.Found, response.status)
        assertTrue(
            response.headers[HttpHeaders.Location]
                .orEmpty()
                .startsWith("https://zitadel.example.com"),
        )
        assertNotNull(response.headers[HttpHeaders.SetCookie])
    }

    @Test
    fun loginGuardRefusesANonHtmlRequestWith401AndAChallenge() = testApplication {
        val fixture = Fixture()
        val reached = AtomicBoolean(false)
        application {
            routing {
                route("/page") {
                    install(ZitadelGuardPlugin) {
                        guard = fixture.auth.guards().login()
                    }
                    get {
                        reached.set(true)
                        call.respondText("ok")
                    }
                }
            }
        }
        val response = createClient {
            followRedirects = false
        }
            .get("/page") {
                header(HttpHeaders.Accept, "application/json")
            }
        assertEquals(HttpStatusCode.Unauthorized, response.status)
        assertNotNull(response.headers[HttpHeaders.WWWAuthenticate])
        assertEquals("", response.bodyAsText())
        assertFalse(reached.get())
    }

    @Test
    fun signedBodyOverOneMiBIsRefusedWith413AndHandlerDoesNotRun() = testApplication {
        val fixture = Fixture()
        val reached = AtomicBoolean(false)
        application {
            routing {
                route("/echo") {
                    install(ZitadelGuardPlugin) {
                        guard = fixture.auth.guards().reject(fixture.api)
                    }
                    post {
                        reached.set(true)
                        call.respondText(call.receiveText())
                    }
                }
            }
        }
        val response =
            client.post("/echo") {
                header(HttpHeaders.Authorization, fixture.bearer(ADA))
                header("signature-input", "sig1=()")
                setBody(ByteArray(1024 * 1024 + 1) { 'a'.code.toByte() })
            }
        assertEquals(HttpStatusCode.PayloadTooLarge, response.status)
        assertFalse(reached.get())
    }

    @Test
    fun signedBodyOfExactlyOneMiBReachesTheHandlerWhole() = testApplication {
        val fixture = Fixture()
        application {
            routing {
                route("/echo") {
                    install(ZitadelGuardPlugin) {
                        guard = fixture.auth.guards().reject(fixture.api)
                    }
                    post { call.respondText(call.receiveText()) }
                }
            }
        }
        val body = "b".repeat(1024 * 1024)
        val response =
            client.post("/echo") {
                header(HttpHeaders.Authorization, fixture.bearer(ADA))
                header("signature-input", "sig1=()")
                setBody(body)
            }
        assertEquals(HttpStatusCode.OK, response.status)
        assertEquals(body.length, response.bodyAsText().length)
    }

    @Test
    fun malformedQueryIsRefusedWith400WithoutInternalText() = testApplication {
        val fixture = Fixture()
        application {
            routing {
                route("/admin") {
                    install(ZitadelGuardPlugin) {
                        guard = fixture.auth.guards().role(fixture.admin, fixture.api, null)
                    }
                    get { call.respondText("ok") }
                }
            }
        }
        val response = client.get {
            url("http://localhost/admin?x={")
            header(HttpHeaders.Authorization, fixture.bearer(ADA))
        }
        assertEquals(HttpStatusCode.BadRequest, response.status)
        assertEquals("", response.bodyAsText())
    }

    @Test
    fun guardInstalledInAMethodBlockFailsAtStartup() = testApplication {
        val fixture = Fixture()
        application {
            routing {
                route("/m") {
                    method(HttpMethod.Get) {
                        install(ZitadelGuardPlugin) {
                            guard = fixture.auth.guards().reject(fixture.api)
                        }
                        handle { call.respondText("ok") }
                    }
                }
            }
        }
        assertFailsWith<IllegalStateException> { client.get("/m") }
    }

    @Test
    fun authenticateProviderRefusesWithout401() = testApplication {
        val fixture = Fixture()
        application {
            install(Authentication) {
                zitadel("zitadel") {
                    guard = fixture.auth.guards().role(fixture.admin, fixture.api, null)
                }
            }
            routing {
                authenticate("zitadel") {
                    get("/api") { call.respondText("ok") }
                }
            }
        }
        val response = client.get("/api")
        assertEquals(HttpStatusCode.Unauthorized, response.status)
        assertNotNull(response.headers[HttpHeaders.WWWAuthenticate])
    }

    @Test
    fun authenticateProviderRefusesWithout403ForAWrongRole() = testApplication {
        val fixture = Fixture()
        application {
            install(Authentication) {
                zitadel("zitadel") {
                    guard = fixture.auth.guards().role(fixture.admin, fixture.api, null)
                }
            }
            routing {
                authenticate("zitadel") {
                    get("/api") { call.respondText("ok") }
                }
            }
        }
        val response = client.get("/api") { header(HttpHeaders.Authorization, fixture.bearer(BOB)) }
        assertEquals(HttpStatusCode.Forbidden, response.status)
    }

    @Test
    fun authenticateProviderSetsThePrincipalOfTheCaller() = testApplication {
        val fixture = Fixture()
        application {
            install(Authentication) {
                zitadel("zitadel") {
                    guard = fixture.auth.guards().role(fixture.admin, fixture.api, null)
                }
            }
            routing {
                authenticate("zitadel") {
                    get("/api") {
                        val caller = call.principal<ZitadelPrincipal>()?.id?.value ?: "nobody"
                        call.respondText(caller)
                    }
                }
            }
        }
        val response = client.get("/api") { bearerAuth(fixture.issuer.token(ADA, AUDIENCE)) }
        assertEquals(HttpStatusCode.OK, response.status)
        assertEquals("ada", response.bodyAsText())
    }

    @Test
    fun optionalAuthenticateRefusesASentBadToken() = testApplication {
        val fixture = Fixture()
        application {
            install(Authentication) {
                zitadel("zitadel") {
                    guard = fixture.auth.guards().role(fixture.admin, fixture.api, null)
                }
            }
            routing {
                authenticate("zitadel", optional = true) {
                    get("/api") { call.respondText("anonymous") }
                }
            }
        }
        val response =
            client.get("/api") { header(HttpHeaders.Authorization, "Bearer not-a-token") }
        assertEquals(HttpStatusCode.Unauthorized, response.status)
    }

    @Test
    fun optionalAuthenticateAnswersAFailureInsteadOfServingAnAnonymousCaller() = testApplication {
        application {
            install(Authentication) {
                zitadel("zitadel") {
                    guard = ZitadelGuard { _, _ ->
                        ZitadelRefuse.of(503, ZitadelErrorCode.SERVER_UNAVAILABLE)
                    }
                }
            }
            routing {
                authenticate("zitadel", optional = true) {
                    get("/api") { call.respondText("anonymous") }
                }
            }
        }
        val response = client.get("/api") { bearerAuth("a-token-the-server-cannot-check") }
        assertEquals(HttpStatusCode.ServiceUnavailable, response.status)
    }

    @Test
    fun authenticateProviderAnswersAServerFailureAndDoesNotRunTheRoute() = testApplication {
        val reached = AtomicBoolean(false)
        application {
            install(Authentication) {
                zitadel("zitadel") {
                    guard = ZitadelGuard { _, _ ->
                        ZitadelRefuse.of(503, ZitadelErrorCode.SERVER_UNAVAILABLE)
                    }
                }
            }
            routing {
                authenticate("zitadel") {
                    get("/api") {
                        reached.set(true)
                        call.respondText("served")
                    }
                }
            }
        }
        val response = client.get("/api")
        assertEquals(HttpStatusCode.ServiceUnavailable, response.status)
        assertFalse(reached.get())
    }

    @Test
    fun optionalAuthenticateServesACallerWithoutAToken() = testApplication {
        val fixture = Fixture()
        application {
            install(Authentication) {
                zitadel("zitadel") {
                    guard = fixture.auth.guards().role(fixture.admin, fixture.api, null)
                }
            }
            routing {
                authenticate("zitadel", optional = true) {
                    get("/api") {
                        call.respondText(
                            call.principal<ZitadelPrincipal>()?.id?.value ?: "anonymous",
                        )
                    }
                }
            }
        }
        val response = client.get("/api")
        assertEquals(HttpStatusCode.OK, response.status)
        assertEquals("anonymous", response.bodyAsText())
    }

    @Test
    fun signedOutVisitorReachesThePageThroughTheSignedOutGuard() = testApplication {
        val fixture = Fixture()
        application {
            routing {
                route("/page") {
                    install(ZitadelGuardPlugin) { guard = fixture.auth.guards().signedOut("/home") }
                    get { call.respondText(ZitadelKtor.principal(call)?.id?.value ?: "visitor") }
                }
            }
        }
        val response = client.get("/page")
        assertEquals(HttpStatusCode.OK, response.status)
        assertEquals("visitor", response.bodyAsText())
    }

    @Test
    fun renewedCookieIsSentWhenTheHandlerRaises() = testApplication {
        application {
            routing {
                route("/page") {
                    install(ZitadelGuardPlugin) {
                        guard = ZitadelGuard { _, _ ->
                            ZitadelProceed(null, null, mapOf("set-cookie" to "renewed=1; Path=/"))
                        }
                    }
                    get { throw IllegalStateException("boom") }
                }
            }
        }
        val response = client.get("/page")
        assertEquals(HttpStatusCode.InternalServerError, response.status)
        assertTrue(
            response.headers.getAll(HttpHeaders.SetCookie).orEmpty().any {
                it.startsWith("renewed=1")
            },
        )
    }
}
