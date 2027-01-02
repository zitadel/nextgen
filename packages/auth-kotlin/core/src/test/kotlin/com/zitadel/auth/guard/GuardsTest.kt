package com.zitadel.auth.guard

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.auth.ZitadelAuthOptions
import com.zitadel.auth.authorize.ZitadelAssurance
import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.config.ZitadelSignInOptions
import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.dialect.ZitadelDialect
import com.zitadel.auth.dialect.ZitadelExpectation
import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.dialect.ZitadelPrincipalKind
import com.zitadel.auth.dialect.ZitadelTokenVerifier
import com.zitadel.auth.dialect.ZitadelV4Dialect
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.identifier.ZitadelAudience
import com.zitadel.auth.identifier.ZitadelIssuer
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelRole
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.identifier.ZitadelTeamId
import com.zitadel.auth.identifier.ZitadelUserId
import com.zitadel.auth.jose.ZitadelClaims
import com.zitadel.auth.jose.ZitadelPemSigner
import com.zitadel.auth.permission.ZitadelAction
import com.zitadel.auth.permission.ZitadelAnswer
import com.zitadel.auth.permission.ZitadelDecider
import com.zitadel.auth.permission.ZitadelObjectRef
import com.zitadel.auth.permission.ZitadelPermissions
import com.zitadel.auth.permission.ZitadelQuestion
import com.zitadel.auth.permission.ZitadelScopeDecider
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.port.ZitadelMemoryCache
import com.zitadel.auth.proof.ZitadelDPoPChecker
import com.zitadel.auth.proof.ZitadelDPoPSender
import com.zitadel.auth.proof.ZitadelProofChecker
import com.zitadel.auth.proof.ZitadelReplayGuard
import com.zitadel.auth.resource.ZitadelProtectedResource
import com.zitadel.auth.session.ZitadelSessions
import com.zitadel.auth.session.ZitadelUserSession
import com.zitadel.auth.session.ZitadelUserSessionSource
import com.zitadel.auth.telemetry.ZitadelAttributes
import com.zitadel.auth.telemetry.ZitadelTelemetry
import com.zitadel.auth.testkit.ZitadelFakeIssuer
import com.zitadel.auth.testkit.ZitadelFakeUser
import com.zitadel.auth.testkit.ZitadelFixedClock
import java.security.KeyPairGenerator
import java.security.spec.ECGenParameterSpec
import java.util.Base64
import java.util.concurrent.atomic.AtomicInteger
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertIs
import kotlin.test.assertNull
import kotlin.test.assertTrue
import org.junit.jupiter.api.Nested

private const val GUARD_URL = "https://app.example.com/orders?a=1"
private val ADMIN: ZitadelRole = ZitadelRole.of("admin")

private fun status(result: ZitadelGuardResult): Int =
    when (result) {
        is ZitadelProceed -> 200
        is ZitadelRedirect -> 302
        is ZitadelRefuse -> result.status
    }

private fun statusOf(guard: ZitadelGuard, request: ZitadelHttpRequest): Int =
    status(guard.decide(request))

private fun challenge(result: ZitadelGuardResult): String? =
    assertIs<ZitadelRefuse>(result).toResponse().header("www-authenticate")

private fun callerOf(result: ZitadelGuardResult): String =
    checkNotNull(assertIs<ZitadelProceed>(result).principal).id.value

private fun principal(id: String): ZitadelPrincipal =
    ZitadelV4Dialect()
        .principal(ZitadelClaims(mapOf("sub" to id, "auth_time" to 1L, "amr" to listOf("mfa"))))

private fun passing(id: String?, calls: AtomicInteger): ZitadelGuard = ZitadelGuard { _, _ ->
    calls.incrementAndGet()
    ZitadelProceed(id?.let { principal(it) }, null)
}

private fun cookieOnly(cookies: List<String>): String =
    cookies.joinToString("; ") { it.split(";", limit = 2)[0] }

private fun signer(): ZitadelPemSigner {
    val generator = KeyPairGenerator.getInstance("EC")
    generator.initialize(ECGenParameterSpec("secp256r1"))
    val encoded = generator.generateKeyPair().private.encoded
    val pem =
        "-----BEGIN PRIVATE KEY-----\n" +
            Base64.getMimeEncoder().encodeToString(encoded) +
            "\n-----END PRIVATE KEY-----\n"
    return ZitadelPemSigner(pem, "ES256", null)
}

private fun hosted(status: Int, signIn: ZitadelSignInOptions?): ZitadelGuards {
    val config =
        ZitadelAuthConfig.builder()
            .issuer("https://id.example.com")
            .projectId("abc")
            .projectSecret("x")
    if (signIn != null) {
        config.signIn(signIn)
    }
    val http = ZitadelHttp { _, _ ->
        ZitadelHttpResponse.json(
            status,
            "{\"session_id\":\"s\",\"project_id\":\"abc\",\"user_id\":\"ada\"}",
        )
    }
    return ZitadelAuth(config.build(), ZitadelAuthOptions.builder().http(http).build()).guards()
}

private fun page(target: String): ZitadelHttpRequest =
    ZitadelHttpRequest.get("https://app.example.com$target")
        .withHeader("cookie", "__Host-zitadel_session_abc=tok")
        .withHeader("accept", "text/html")

class GuardsTest {
    private val clock = ZitadelFixedClock(1_800_000_000L)
    private val issuer = ZitadelFakeIssuer("https://issuer.example.com", clock)
    private val expectation =
        ZitadelExpectation(
            ZitadelIssuer.of(issuer.issuer()),
            listOf(ZitadelAudience.of("app")),
            null,
        )
    private val codes: MutableList<Any?> = mutableListOf()

    private fun auth(
        decider: ZitadelDecider? = null,
        dialect: ZitadelDialect? = null,
    ): ZitadelAuth {
        val telemetry =
            object : ZitadelTelemetry {
                override fun <T> observe(
                    span: String,
                    attributes: MutableMap<String, Any>,
                    work: (MutableMap<String, Any>) -> T,
                ): T {
                    val result = work(attributes)
                    if (span == ZitadelAttributes.SPAN_GUARD_DECIDE) {
                        codes.add(attributes[ZitadelAttributes.ERROR_CODE])
                    }
                    return result
                }
            }
        return ZitadelAuth(
            ZitadelAuthConfig.builder()
                .issuer(issuer.issuer())
                .clientId("app")
                .redirectUrl("https://app.example.com/auth/callback")
                .secrets(ZitadelFakeUser.TEST_SECRET)
                .lifetime(3600, 86_400)
                .build(),
            ZitadelAuthOptions.builder()
                .http(issuer)
                .clock(clock)
                .telemetry(telemetry)
                .decider(decider)
                .dialect(dialect)
                .build(),
        )
    }

    private fun user(): ZitadelFakeUser = ZitadelFakeUser.named("user-1").inTeam("t")

    private fun cookie(user: ZitadelFakeUser): String? =
        user.request("GET", "/", clock).header("cookie")

    private fun get(): ZitadelHttpRequest =
        ZitadelHttpRequest.get(GUARD_URL).withHeader("accept", "text/html")

    private fun signedIn(user: ZitadelFakeUser): ZitadelHttpRequest =
        get().withHeader("cookie", cookie(user))

    private fun signedIn(): ZitadelHttpRequest = signedIn(user())

    private fun apiToken(): String =
        issuer.sign(mapOf("sub" to "ada", "aud" to "app", "amr" to listOf("pwd")))

    private fun bearer(token: String): ZitadelHttpRequest =
        get().withHeader("authorization", "Bearer $token")

    private fun tokens(vararg callers: ZitadelPrincipalKind): ZitadelRejectOptions =
        ZitadelRejectOptions.of(expectation, *callers)

    @Nested
    inner class BuiltInGuards {
        private val auth = auth()
        private val login = auth.guards().login()
        private val mfa = ZitadelAssurance(true, null, null)

        @Test
        fun letsASessionThrough() {
            assertEquals("user-1", callerOf(login.decide(signedIn())))
        }

        @Test
        fun sendsAUserWithoutASessionToTheLogin() {
            val redirect = assertIs<ZitadelRedirect>(login.decide(get()))
            assertTrue(redirect.location.contains("/authorize?"))
            assertTrue(redirect.cookies[0].contains("zitadel-attempt"))
        }

        @Test
        fun answers401OnAnApiRoute() {
            val missing = auth.guards().reject().decide(get())
            assertEquals(401, status(missing))
            assertEquals("Bearer", challenge(missing))
        }

        @Test
        fun answers401WithAChallengeToALoginForANonHtmlPageLoad() {
            val request = ZitadelHttpRequest.get(GUARD_URL).withHeader("accept", "application/json")
            val refused = login.decide(request)
            assertEquals(401, status(refused))
            assertEquals("Bearer", challenge(refused))
        }

        @Test
        fun answers401WithAChallengeToALoginForAWildcardAccept() {
            val request = ZitadelHttpRequest.get(GUARD_URL).withHeader("accept", "*/*")
            assertEquals(401, status(login.decide(request)))
        }

        @Test
        fun answers401WithAChallengeToALoginForAWrite() {
            val request = ZitadelHttpRequest.of("POST", GUARD_URL).withHeader("accept", "text/html")
            assertEquals(401, status(login.decide(request)))
        }

        @Test
        fun answers401WithAChallengeToARoleGuardForABearerCallerWithoutASession() {
            val refused = auth.guards().role(ADMIN).decide(bearer(apiToken()))
            assertEquals(401, status(refused))
            assertEquals("Bearer", challenge(refused))
        }

        @Test
        fun acceptsASessionOnAnApiRoute() {
            assertEquals(200, statusOf(auth.guards().reject(), signedIn()))
        }

        @Test
        fun acceptsAServiceTokenOnlyWhereServicesAreCallers() {
            val service = issuer.serviceToken("svc", "app")
            val open =
                auth
                    .guards()
                    .reject(tokens(ZitadelPrincipalKind.USER, ZitadelPrincipalKind.SERVICE))
            assertEquals("svc", callerOf(open.decide(bearer(service))))
            assertEquals(403, statusOf(auth.guards().reject(tokens()), bearer(service)))
        }

        @Test
        fun answersAnApiCallerWithAChallengeAfterTheGuardOfTheApi() {
            val guard = auth.guards().stepUp(mfa, auth.guards().reject(tokens()))
            val weak = guard.decide(bearer(apiToken()))
            assertTrue(challenge(weak).orEmpty().contains("insufficient_user_authentication"))
        }

        @Test
        fun startsANewLoginForAWebSessionThatIsTooWeak() {
            val again = assertIs<ZitadelRedirect>(auth.guards().stepUp(mfa).decide(signedIn()))
            assertTrue(again.location.contains("acr_values=mfa"))
        }

        @Test
        fun letsAStrongEnoughLoginPass() {
            assertEquals(200, statusOf(auth.guards().stepUp(mfa), signedIn(user().withMfa())))
        }

        @Test
        fun refusesToBuildAStepUpWithAMaximumAgeOf0() {
            assertFailsWith<ZitadelAuthException> {
                auth.guards().stepUp(ZitadelAssurance(false, 0L, null))
            }
        }

        @Test
        fun passesARequestThatEveryGuardPasses() {
            val all = ZitadelAllGuards(login, auth.guards().role(ADMIN))
            assertEquals(200, statusOf(all, signedIn(user().withRole("admin"))))
        }

        @Test
        fun stopsAtTheFirstGuardThatDoesNotProceed() {
            val calls = AtomicInteger()
            val refusing = ZitadelGuard { _, _ ->
                ZitadelRefuse.of(403, ZitadelErrorCode.PERMISSION_MISSING)
            }
            assertEquals(403, statusOf(ZitadelAllGuards(refusing, passing("a", calls)), get()))
            assertEquals(0, calls.get())
        }

        @Test
        fun refusesAnEmptyList() {
            assertFailsWith<ZitadelAuthException> { ZitadelAllGuards() }
        }

        @Test
        fun namesABadBearerTokenInTheChallenge() {
            val result = auth.guards().reject(tokens()).decide(bearer("nonsense"))
            assertEquals("Bearer error=\"invalid_token\"", challenge(result))
        }

        @Test
        fun answersAnAmbiguousBearerWith400() {
            val result =
                auth
                    .guards()
                    .reject(tokens())
                    .decide(bearer("a b").withHeader("cookie", cookie(user())))
            assertEquals(400, status(result))
            assertEquals("Bearer error=\"invalid_request\"", challenge(result))
        }

        @Test
        fun checksTheCallerOfTheGuardBeforeIt() {
            val all = ZitadelAllGuards(auth.guards().reject(tokens()), auth.guards().stepUp(mfa))
            assertTrue(
                challenge(all.decide(bearer(apiToken())))
                    .orEmpty()
                    .contains("insufficient_user_authentication"),
            )
        }

        @Test
        fun doesNotSendAPostToTheLoginPage() {
            for (stepUp in listOf(false, true)) {
                val post = ZitadelHttpRequest.of("POST", GUARD_URL)
                val guard = if (stepUp) auth.guards().stepUp(mfa) else login
                val request = if (stepUp) post.withHeader("cookie", cookie(user())) else post
                assertEquals(401, statusOf(guard, request))
            }
        }

        @Test
        fun runsTheInnerGuardAlsoWithACallerThatAMiddlewareFound() {
            val calls = AtomicInteger()
            val context = ZitadelGuardContext()
            context.chainPrincipal = principal("a")
            val result = auth.guards().stepUp(mfa, passing(null, calls)).decide(get(), context)
            assertEquals(1, calls.get())
            assertEquals("refuse", result.kind())
        }

        @Test
        fun handsACallerOfAllOnlyToTheGuardThatFoundIt() {
            val first = AtomicInteger()
            val second = AtomicInteger()
            val inner = passing("a", first)
            val all =
                ZitadelAllGuards(
                    inner,
                    auth.guards().stepUp(mfa, inner),
                    auth.guards().stepUp(mfa, passing("b", second)),
                )
            assertEquals(403, statusOf(all, get()))
            assertEquals(1, first.get())
            assertEquals(1, second.get())
        }

        @Test
        fun letsALoginGuardInsideAllTakeTheCheckedTokenCaller() {
            val all =
                ZitadelAllGuards(auth.guards().reject(tokens()), auth.guards().actor(emptyList()))
            assertEquals(200, statusOf(all, bearer(apiToken())))
        }

        @Test
        fun appliesTheCallersOfALaterApiGuardToTheCheckedCaller() {
            val both =
                auth
                    .guards()
                    .reject(tokens(ZitadelPrincipalKind.USER, ZitadelPrincipalKind.SERVICE))
            val later = auth.guards().stepUp(mfa, auth.guards().reject(tokens()))
            val result =
                ZitadelAllGuards(both, later).decide(bearer(issuer.serviceToken("svc", "app")))
            assertEquals(403, status(result))
            assertNull(challenge(result))
        }

        @Test
        fun givesAGuardWithoutSessionsNoCallerOfASession() {
            val tokenOnly =
                ZitadelRejectGuard(
                    ZitadelGuardParts(
                        null,
                        null,
                        null,
                        null,
                        null,
                        null,
                        0L,
                        null,
                        null,
                        null,
                        null,
                    ),
                    null,
                )
            val all = ZitadelAllGuards(login, auth.guards().stepUp(mfa, tokenOnly))
            assertEquals(401, statusOf(all, signedIn()))
        }

        @Test
        fun refusesAGuardThatFindsAnotherCaller() {
            val all = ZitadelAllGuards(passing("a", AtomicInteger()), passing("b", AtomicInteger()))
            assertEquals(403, statusOf(all, get()))
        }

        @Test
        fun answersARequestWithASession() {
            val cases =
                listOf(
                    RequestCase("sec-fetch-site", "cross-site", "GET", 200),
                    RequestCase("sec-fetch-site", "same-origin", "POST", 200),
                    RequestCase("sec-fetch-site", "none", "POST", 200),
                    RequestCase("x-none", "a", "DELETE", 200),
                    RequestCase("origin", "https://app.example.com", "PUT", 200),
                    RequestCase("sec-fetch-site", "same-site", "POST", 403),
                    RequestCase("sec-fetch-site", "cross-site", "PATCH", 403),
                    RequestCase("origin", "https://evil.example.com", "POST", 403),
                    RequestCase("origin", "null", "POST", 403),
                )
            for (case in cases) {
                val request =
                    ZitadelHttpRequest.of(case.method, GUARD_URL)
                        .withHeader("cookie", cookie(user()))
                        .withHeader(case.header, case.value)
                assertEquals(case.expected, statusOf(login, request))
                assertEquals(case.expected, statusOf(auth.guards().reject(), request))
            }
        }

        @Test
        fun letsATokenWriteFromAnotherSite() {
            val request =
                ZitadelHttpRequest.of("POST", GUARD_URL)
                    .withHeader("authorization", "Bearer ${apiToken()}")
                    .withHeader("sec-fetch-site", "cross-site")
            assertEquals(200, statusOf(auth.guards().reject(tokens()), request))
        }

        @Test
        fun givesAllNoCallerThatOnlyAMiddlewareFound() {
            val guard = auth.guards().stepUp(mfa, ZitadelAllGuards(passing(null, AtomicInteger())))
            val context = ZitadelGuardContext()
            context.chainPrincipal = principal("a")
            assertEquals("refuse", guard.decide(get(), context).kind())
        }
    }

    @Nested
    inner class ActorGuard {
        private val auth = auth()

        private fun actingFor(actor: String): ZitadelHttpRequest {
            val session = ZitadelFakeUser.session(clock).actor(ZitadelUserId.of(actor)).build()
            val cookies = auth.sessions().save(session)
            return get().withHeader("cookie", cookieOnly(cookies))
        }

        @Test
        fun refusesACallerThatActsForAnotherPerson() {
            val request = actingFor("boss")
            assertEquals(403, statusOf(auth.guards().actor(emptyList()), request))
            assertEquals(
                200,
                statusOf(auth.guards().actor(listOf(ZitadelUserId.of("boss"))), request),
            )
        }

        @Test
        fun letsACallerThatActsForNobodyPass() {
            assertEquals(200, statusOf(auth.guards().actor(emptyList()), signedIn()))
        }

        @Test
        fun refusesAnActorThatIsNotAllowed() {
            val guard = auth.guards().actor(listOf(ZitadelUserId.of("support")))
            assertEquals(403, statusOf(guard, actingFor("eve")))
        }

        @Test
        fun refusesWhenTheInnerGuardPassesWithoutACaller() {
            val nobody = ZitadelGuard { _, _ -> ZitadelProceed.anonymous() }
            assertEquals(403, statusOf(ZitadelActorGuard(nobody, null), get()))
        }
    }

    @Nested
    inner class ARefusalWithoutACauseIsRecorded {
        @Test
        fun recordsTheCodeOnTheSpanOfTheGuard() {
            val auth = auth()
            val request = signedIn()
            assertEquals(403, statusOf(auth.guards().role(ADMIN), request))
            assertEquals(listOf<Any?>("permission_missing"), codes)
        }
    }

    @Nested
    inner class PermissionGuard {
        private val target = ZitadelObjectRef("order", "1")
        private val edit = ZitadelAction.of("edit")

        @Test
        fun answersTheScope() {
            val cases = listOf("orders:read" to 200, "admin" to 403)
            for ((scope, expected) in cases) {
                val guard = auth().guards().scope(ZitadelScope.of(scope))
                assertEquals(expected, statusOf(guard, signedIn(user().withScope("orders:read"))))
            }
        }

        @Test
        fun followsADecider() {
            val cases =
                listOf(
                    "allows" to 200,
                    "refuses" to 403,
                    "allowsForAnObject" to 200,
                    "isDown" to 503,
                    "isBroken" to 403,
                )
            for ((behaviour, expected) in cases) {
                val decider =
                    object : ZitadelDecider {
                        override fun answers(): Set<String> = setOf("action")

                        override fun decide(questions: List<ZitadelQuestion>): List<ZitadelAnswer> {
                            if (behaviour == "isDown") {
                                throw ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE)
                            }
                            if (behaviour == "isBroken") {
                                throw IllegalStateException("boom")
                            }
                            return questions.map {
                                ZitadelAnswer(behaviour.startsWith("allows"), null)
                            }
                        }
                    }
                val auth = auth(decider)
                val guard =
                    if (behaviour == "allowsForAnObject") {
                        auth.guards().permission(edit, target)
                    } else {
                        auth.guards().permission(edit)
                    }
                assertEquals(expected, statusOf(guard, signedIn()))
            }
        }

        @Test
        fun refusesToBuildForAnActionWithoutADecider() {
            assertFailsWith<ZitadelAuthException> {
                auth().guards().permission(ZitadelAction.of("read"))
            }
        }
    }

    @Nested
    inner class ARoleGuardNeedsATeam {
        @Test
        fun answers() {
            val cases =
                listOf(
                    Triple("t", "t", 200),
                    Triple("other", "t", 403),
                    Triple("none", "none", 403),
                    Triple("none", "t", 403),
                )
            for ((team, roleTeam, expected) in cases) {
                val auth = auth(dialect = ZitadelV4Dialect())
                val claims: Map<String, Any?> =
                    if (roleTeam == "none") {
                        emptyMap()
                    } else {
                        mapOf(
                            "urn:zitadel:iam:org:project:roles" to
                                mapOf("admin" to mapOf(roleTeam to "example.com")),
                        )
                    }
                val session =
                    ZitadelFakeUser.session(clock)
                        .team(if (team == "none") null else ZitadelTeamId.of(team))
                        .claims(claims)
                        .build()
                val cookies = auth.sessions().save(session)
                val request = get().withHeader("cookie", cookieOnly(cookies))
                assertEquals(expected, statusOf(auth.guards().role(ADMIN), request))
            }
        }

        @Test
        fun looksAtTheNamedTeam() {
            val guard = auth().guards().role(ADMIN, null, ZitadelTeamId.of("other"))
            assertEquals(403, statusOf(guard, signedIn(user().withRole("admin"))))
        }
    }

    @Nested
    inner class AHostedUserPassesTheLoginGuard {
        @Test
        fun namesTheCaller() {
            assertEquals("ada", callerOf(hosted(200, null).login().decide(page("/a"))))
        }
    }

    @Nested
    inner class AHostedGuardSendsToTheLoginPage {
        @Test
        fun keepsTheRequestedPageAndClearsTheRefusedCookie() {
            val guard = hosted(401, ZitadelSignInOptions(null, null, "acme")).login()
            val request = page("/reports?tab=open")
            val context = ZitadelGuardContext()
            val redirect = assertIs<ZitadelRedirect>(guard.decide(request, context))
            assertEquals("/login?next=%2Freports%3Ftab%3Dopen&team_id=acme", redirect.location)
            assertEquals(1, context.cookies(request).size)
        }
    }

    @Nested
    inner class AGuardCanHaveItsOwnSignInOptions {
        @Test
        fun replacesThoseOfTheSettings() {
            val guard = hosted(401, null).login(ZitadelSignInOptions(null, "reauth", null))
            val redirect = assertIs<ZitadelRedirect>(guard.decide(page("/a")))
            assertEquals("/login?flow_purpose=reauth&next=%2Fa", redirect.location)
        }

        @Test
        fun refusesWrongOnes() {
            val guard = hosted(401, null).login(ZitadelSignInOptions(null, "other", null))
            assertEquals(500, statusOf(guard, page("/a")))
        }
    }

    @Nested
    inner class AHostedGuardRefusesAWrite {
        @Test
        fun answers401() {
            val request =
                ZitadelHttpRequest.of("POST", "https://app.example.com/a")
                    .withHeader("cookie", "__Host-zitadel_session_abc=tok")
            assertEquals(401, statusOf(hosted(401, null).login(), request))
        }
    }

    @Nested
    inner class ALoginPageBehindItsGuardIsAnError {
        @Test
        fun answers500InsteadOfALoop() {
            assertEquals(500, statusOf(hosted(401, null).login(), page("/login/")))
        }
    }

    @Nested
    inner class ATokenDecidesTheRequest {
        private val app = auth()

        private fun badTokenBesideACookie(): ZitadelHttpRequest =
            signedIn().withHeader("authorization", "Bearer nonsense")

        @Test
        fun refusesABadTokenNextToAGoodCookie() {
            assertEquals(401, statusOf(app.guards().login(), badTokenBesideACookie()))
        }

        @Test
        fun givesTheHandlerNoSessionForABadTokenNextToAGoodCookie() {
            val opened = app.middleware().open(badTokenBesideACookie())
            assertNull(opened.response)
            assertNull(opened.session)
        }

        @Test
        fun doesNotUseTheCookieOfALoginGuardNextToAToken() {
            assertEquals(200, statusOf(app.guards().login(), signedIn()))
            val withCookie = bearer(apiToken()).withHeader("cookie", cookie(user()))
            assertEquals(401, statusOf(app.guards().login(), withCookie))
        }

        @Test
        fun refusesTwoInstancesThatFindDifferentCallers() {
            val all = ZitadelAllGuards(guardVerifying("ada"), guardVerifying("bob"))
            assertEquals(403, statusOf(all, bearer(apiToken())))
        }

        private fun guardVerifying(name: String): ZitadelGuard {
            val verifier = ZitadelTokenVerifier { _, _ -> principal(name) }
            val instance =
                ZitadelAuth(
                    ZitadelAuthConfig.builder()
                        .issuer(issuer.issuer())
                        .clientId("app")
                        .redirectUrl("https://app.example.com/auth/callback")
                        .secrets(ZitadelFakeUser.TEST_SECRET)
                        .lifetime(3600, 86_400)
                        .build(),
                    ZitadelAuthOptions.builder()
                        .http(issuer)
                        .clock(clock)
                        .tokenVerifier(verifier)
                        .build(),
                )
            return instance
                .resource(
                    ZitadelResourceUrl.of("https://app.example.com"),
                    ZitadelProtectedResource.Options(
                        listOf(ZitadelAudience.of("app")),
                        null,
                        null,
                        null,
                        null,
                        null,
                        null,
                        false,
                    ),
                )
                .guard()
        }
    }

    @Nested
    inner class AChainChecksTheCallerItReturns {
        private val app = auth()
        private val mfa = ZitadelAssurance(true, null, null)
        private val resource: ZitadelGuard =
            app.resource(
                    ZitadelResourceUrl.of("https://app.example.com"),
                    ZitadelProtectedResource.Options(
                        listOf(ZitadelAudience.of("app")),
                        null,
                        null,
                        null,
                        null,
                        null,
                        null,
                        false,
                    ),
                )
                .guard()

        private fun mixed(stored: ZitadelFakeUser, claims: Map<String, Any?>): ZitadelHttpRequest {
            val token =
                LinkedHashMap<String, Any?>(
                    mapOf("sub" to "bob", "aud" to "app", "amr" to listOf("pwd")),
                )
            token.putAll(claims)
            return signedIn(stored).withHeader("authorization", "Bearer ${issuer.sign(token)}")
        }

        private fun admin(): ZitadelFakeUser = user().withRole("admin")

        @Test
        fun refusesATokenWithoutTheRoleNextToTheSessionOfAnAdmin() {
            val all = ZitadelAllGuards(resource, app.guards().role(ADMIN))
            assertEquals(403, statusOf(all, mixed(admin(), emptyMap())))
        }

        @Test
        fun refusesStepUpOnTheTokenCallerNextToAStrongerSession() {
            val all = ZitadelAllGuards(resource, app.guards().stepUp(mfa))
            assertEquals(401, statusOf(all, mixed(admin().withMfa(), emptyMap())))
        }

        @Test
        fun refusesAnActorTokenNextToTheSessionOfACallerWithoutAnActor() {
            val all = ZitadelAllGuards(resource, app.guards().actor(emptyList()))
            assertEquals(403, statusOf(all, mixed(admin(), mapOf("act" to mapOf("sub" to "eve")))))
        }

        @Test
        fun checksTheTokenCallerNextToAWeakerSession() {
            val all = ZitadelAllGuards(resource, app.guards().stepUp(mfa))
            assertEquals("bob", callerOf(all.decide(mixed(admin(), mapOf("amr" to listOf("mfa"))))))
        }

        @Test
        fun refusesAResourceGuardThatFindsAnotherCallerThanTheSession() {
            val all = ZitadelAllGuards(app.guards().login(), resource)
            assertEquals(401, statusOf(all, mixed(admin(), emptyMap())))
        }

        @Test
        fun doesNotLetALoginGuardInsideAnActorGuardReuseAServiceCaller() {
            val service = issuer.serviceToken("svc", "app")
            val all =
                ZitadelAllGuards(
                    app.guards()
                        .reject(tokens(ZitadelPrincipalKind.USER, ZitadelPrincipalKind.SERVICE)),
                    app.guards().actor(emptyList()),
                )
            assertEquals(401, statusOf(all, bearer(service)))
        }

        @Test
        fun doesNotPassTheRoleOfAnotherInstanceOnTheTokenCaller() {
            val all = ZitadelAllGuards(resource, auth().guards().role(ADMIN))
            assertEquals(401, statusOf(all, mixed(admin(), emptyMap())))
        }

        @Test
        fun refusesStackedGuardsThatFindDifferentCallers() {
            val context = ZitadelGuardContext()
            val request = mixed(admin(), emptyMap())
            assertEquals(200, status(context.approve(resource, resource.decide(request, context))))
            val roleGuard = app.guards().role(ADMIN)
            assertEquals(
                401,
                status(context.approve(roleGuard, roleGuard.decide(request, context))),
            )
        }
    }

    @Nested
    inner class AGuardReusesOnlyTheCallerOfItsOwnInstance {
        private val first = auth()
        private val second = otherInstance()

        private fun otherInstance(): ZitadelAuth =
            ZitadelAuth(
                ZitadelAuthConfig.builder()
                    .issuer(issuer.issuer())
                    .clientId("app")
                    .redirectUrl("https://app.example.com/auth/callback")
                    .secrets("another-secret-of-more-than-32-bytes")
                    .lifetime(3600, 86_400)
                    .build(),
                ZitadelAuthOptions.builder().http(issuer).clock(clock).build(),
            )

        @Test
        fun doesNotPassARejectGuardOnTheSessionOfAnotherInstance() {
            val all =
                ZitadelAllGuards(
                    first.guards().login(),
                    second
                        .guards()
                        .stepUp(
                            ZitadelAssurance(true, null, null),
                            second.guards().reject(tokens()),
                        ),
                )
            assertEquals(401, statusOf(all, signedIn()))
        }

        @Test
        fun runsTheLoginOfAnotherInstanceAfterACallerOfThisOne() {
            val all =
                ZitadelAllGuards(
                    first.guards().reject(tokens()),
                    second.guards().actor(emptyList()),
                )
            assertEquals(401, statusOf(all, bearer(apiToken())))
        }
    }

    @Nested
    inner class ASessionIsOpenedOnceForEachInstance {
        private fun counting(loads: AtomicInteger): ZitadelSessions =
            ZitadelSessions(
                object : ZitadelUserSessionSource {
                    override fun load(request: ZitadelHttpRequest): ZitadelUserSession? {
                        loads.incrementAndGet()
                        return null
                    }

                    override fun save(session: ZitadelUserSession): List<String> = emptyList()

                    override fun end(session: ZitadelUserSession): List<String> = emptyList()
                },
                null,
                null,
                null,
                null,
                10,
            )

        @Test
        fun doesNotGiveOneInstanceTheSessionOfAnother() {
            val first = AtomicInteger()
            val second = AtomicInteger()
            val one = counting(first)
            val other = counting(second)
            val context = ZitadelGuardContext()
            val request = page("/a")
            context.open(one, request)
            context.open(other, request)
            context.open(one, request)
            assertEquals(listOf(1, 1), listOf(first.get(), second.get()))
        }
    }

    @Nested
    inner class AHostedGuardAnswers503WithoutAVerdict {
        @Test
        fun keepsTheCookie() {
            val request = page("/a")
            val context = ZitadelGuardContext()
            assertEquals(503, status(hosted(500, null).login().decide(request, context)))
            assertEquals(emptyList<String>(), context.cookies(request))
        }
    }

    @Nested
    inner class SignedOutGuard {
        @Test
        fun handles() {
            val cases =
                listOf(
                    SignedOutCase(200, "/login", 302, "/home"),
                    SignedOutCase(401, "/login", 200, null),
                    SignedOutCase(500, "/login", 200, null),
                    SignedOutCase(200, "/login?flow=1", 200, null),
                    SignedOutCase(200, "/login?auth_request=1", 200, null),
                    SignedOutCase(200, "/login?flow_purpose=reauth", 200, null),
                    SignedOutCase(200, "/login?flow_purpose=login", 302, "/home"),
                    SignedOutCase(200, "/home/", 500, null),
                )
            for (case in cases) {
                val result = hosted(case.server, null).signedOut("/home").decide(page(case.target))
                assertEquals(case.expected, status(result))
                assertEquals(case.location, (result as? ZitadelRedirect)?.location)
            }
        }
    }

    @Nested
    inner class AVisitorOfTheSignedOutPageHasNoCaller {
        @Test
        fun passesWithoutOne() {
            for (server in listOf(401, 500)) {
                val result = hosted(server, null).signedOut("/home").decide(page("/login"))
                assertNull(assertIs<ZitadelProceed>(result).principal)
            }
        }
    }

    @Nested
    inner class ASignedOutGuardNeedsALocalTarget {
        @Test
        fun refusesAnotherSite() {
            val guards = hosted(200, null)
            assertFailsWith<ZitadelAuthException> { guards.signedOut("//evil.example") }
        }
    }

    @Nested
    inner class ARejectGuardChecksProofs {
        private val api = ZitadelResourceUrl.of("https://orders.example.com")
        private val sender = ZitadelDPoPSender(signer(), ZitadelClock.SYSTEM)
        private val checker: ZitadelProofChecker =
            ZitadelDPoPChecker(
                ZitadelReplayGuard(ZitadelMemoryCache()),
                null,
                null,
                null,
                false,
                ZitadelClock.SYSTEM,
                null,
            )
        private val verifier = ZitadelTokenVerifier { token, _ ->
            ZitadelV4Dialect()
                .principal(
                    ZitadelClaims(
                        mapOf(
                            "sub" to "ada",
                            "auth_time" to 1L,
                            "cnf" to mapOf("jkt" to sender.thumbprint()),
                        ),
                    ),
                    token,
                )
        }
        private val parts =
            ZitadelGuardParts(
                null,
                ZitadelV4Dialect(),
                null,
                verifier,
                null,
                clock,
                0L,
                null,
                null,
                null,
                null,
            )

        private fun guard(proofs: Boolean): ZitadelGuard =
            ZitadelRejectGuard(
                parts,
                ZitadelRejectOptions(
                    null,
                    expectation,
                    if (proofs) api else null,
                    if (proofs) listOf(checker) else null,
                    false,
                ),
            )

        private fun request(kind: String): ZitadelHttpRequest {
            val request = ZitadelHttpRequest.get(api.value + "/orders")
            return when (kind) {
                "bearer" -> request.withHeader("authorization", "Bearer at")
                "signed" -> sender.prove(request, ZitadelAccessToken.of("at"), null)
                else -> request
            }
        }

        @Test
        fun answers() {
            val cases =
                listOf(
                    ProofCase("true", "signed", 200, null),
                    ProofCase("true", "bearer", 401, "DPoP error=\"invalid_token\""),
                    ProofCase("false", "bearer", 401, "Bearer error=\"invalid_token\""),
                    ProofCase("false", "signed", 401, "Bearer error=\"invalid_token\""),
                    ProofCase("true", "none", 401, "DPoP algs="),
                )
            for (case in cases) {
                val result = guard(case.proofs == "true").decide(request(case.kind))
                assertEquals(case.expected, status(result))
                val says = case.says
                if (says != null) {
                    assertTrue(
                        challenge(result).orEmpty().startsWith(says),
                        challenge(result).orEmpty(),
                    )
                }
            }
        }

        @Test
        fun answers429ToAUserWithTooManyUnexpiredProofs() {
            val one =
                ZitadelDPoPChecker(
                    ZitadelReplayGuard(ZitadelMemoryCache()),
                    null,
                    null,
                    null,
                    false,
                    ZitadelClock.SYSTEM,
                    1,
                )
            val guard =
                ZitadelRejectGuard(
                    parts,
                    ZitadelRejectOptions(null, expectation, api, listOf(one), false),
                )
            guard.decide(request("signed"))
            val response = assertIs<ZitadelRefuse>(guard.decide(request("signed"))).toResponse()
            assertEquals(429, response.status)
            assertEquals("5", response.header("retry-after"))
            assertNull(response.header("www-authenticate"))
        }

        @Test
        fun refusesToBuild() {
            val flaws = listOf("expectation", "http", "noChecker")
            for (flaw in flaws) {
                val checkers: List<ZitadelProofChecker> =
                    if (flaw == "noChecker") emptyList() else listOf(checker)
                assertFailsWith<ZitadelAuthException> {
                    ZitadelRejectGuard(
                        parts,
                        ZitadelRejectOptions(
                            null,
                            if (flaw == "expectation") null else expectation,
                            if (flaw == "http") ZitadelResourceUrl.of("http://orders.example.com")
                            else api,
                            checkers,
                            false,
                        ),
                    )
                }
            }
        }

        @Test
        fun refusesARoleGuardOfAnApiToRedirect() {
            val guards =
                ZitadelGuards(
                    ZitadelGuardParts(
                        null,
                        ZitadelV4Dialect(),
                        null,
                        parts.verifier,
                        ZitadelPermissions(listOf(ZitadelScopeDecider())),
                        clock,
                        0L,
                        null,
                        null,
                        null,
                        null,
                    ),
                )
            val guard =
                guards.scope(
                    ZitadelScope.of("a"),
                    ZitadelRejectOptions(null, expectation, api, listOf(checker), false),
                )
            assertEquals(401, statusOf(guard, request("bearer")))
        }
    }

    @Nested
    inner class AllKeepsTheHeadersOfEveryGuard {
        private fun adding(name: String): ZitadelGuard = ZitadelGuard { _, _ ->
            ZitadelProceed(null, null, mapOf(name to "1"))
        }

        @Test
        fun addsTheHeadersOfBothGuards() {
            val result = ZitadelAllGuards(adding("dpop-nonce"), adding("x-other")).decide(get())
            assertEquals(
                mapOf("dpop-nonce" to "1", "x-other" to "1"),
                assertIs<ZitadelProceed>(result).headers,
            )
        }

        @Test
        fun addsTheHeadersOfAGuardThatIsUsedAgainOnce() {
            val first = ZitadelGuard { _, _ ->
                ZitadelProceed(principal("a"), null, mapOf("dpop-nonce" to "n"))
            }
            val all =
                ZitadelAllGuards(
                    first,
                    auth().guards().stepUp(ZitadelAssurance(true, null, null), first),
                )
            assertEquals("n", assertIs<ZitadelProceed>(all.decide(get())).headers["dpop-nonce"])
        }
    }

    @Nested
    inner class GuardOptionsThatTheGuardDoesNotUseAreRefused {
        private val scope = ZitadelScope.of("orders:read")

        @Test
        fun refuses() {
            val cases =
                listOf(
                    Pair("signIn", "login"),
                    Pair("problemDetails", "role"),
                    Pair("problemDetails", "scope"),
                )
            for ((field, guard) in cases) {
                val guards = auth().guards()
                val details = ZitadelRejectOptions(null, null, null, null, true)
                val attempt: () -> Unit =
                    when (guard) {
                        "login" ->
                            fun() {
                                guards.login(ZitadelSignInOptions.none())
                            }
                        "role" ->
                            fun() {
                                guards.role(ADMIN, details, null)
                            }
                        else ->
                            fun() {
                                guards.scope(scope, details)
                            }
                    }
                val refused = assertFailsWith<ZitadelAuthException> { attempt() }
                assertEquals(ZitadelErrorCode.CONFIG_INVALID, refused.code())
                assertTrue(refused.message.orEmpty().contains(field), refused.message.orEmpty())
            }
        }

        @Test
        fun keepsTheOptionsThatAGuardUses() {
            val guards = auth().guards()
            guards.role(
                ADMIN,
                ZitadelRejectOptions(listOf(ZitadelPrincipalKind.USER), null, null, null, false),
                ZitadelTeamId.of("t"),
            )
            guards.reject(ZitadelRejectOptions(null, null, null, null, true))
        }
    }
}

private class RequestCase(
    val header: String,
    val value: String,
    val method: String,
    val expected: Int,
)

private class ProofCase(val proofs: String, val kind: String, val expected: Int, val says: String?)

private class SignedOutCase(
    val server: Int,
    val target: String,
    val expected: Int,
    val location: String?,
)
