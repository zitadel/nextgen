package com.zitadel.auth.resource

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.auth.ZitadelAuthOptions
import com.zitadel.auth.authorize.ZitadelAssurance
import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.dialect.ZitadelPrincipalKind
import com.zitadel.auth.dialect.ZitadelTokenVerifier
import com.zitadel.auth.dialect.ZitadelV4Dialect
import com.zitadel.auth.dialect.ZitadelV5Dialect
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.guard.ZitadelAllGuards
import com.zitadel.auth.guard.ZitadelGuardResult
import com.zitadel.auth.guard.ZitadelProceed
import com.zitadel.auth.guard.ZitadelRefuse
import com.zitadel.auth.identifier.ZitadelAudience
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelRole
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.jose.ZitadelClaims
import com.zitadel.auth.jose.ZitadelPemSigner
import com.zitadel.auth.permission.ZitadelAnswer
import com.zitadel.auth.permission.ZitadelDecider
import com.zitadel.auth.permission.ZitadelQuestion
import com.zitadel.auth.port.ZitadelAddOutcome
import com.zitadel.auth.port.ZitadelCache
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelMemoryCache
import com.zitadel.auth.port.ZitadelQuota
import com.zitadel.auth.proof.ZitadelDPoPChecker
import com.zitadel.auth.proof.ZitadelDPoPSender
import com.zitadel.auth.proof.ZitadelHttpSignatureChecker
import com.zitadel.auth.proof.ZitadelHttpSignatureSender
import com.zitadel.auth.proof.ZitadelProofChecker
import com.zitadel.auth.proof.ZitadelReplayGuard
import com.zitadel.auth.testkit.ZitadelFakeIssuer
import com.zitadel.auth.testkit.ZitadelFakeUser
import com.zitadel.auth.testkit.ZitadelFixedClock
import java.net.URI
import java.nio.charset.StandardCharsets
import java.security.KeyPairGenerator
import java.security.spec.ECGenParameterSpec
import java.time.Duration
import java.util.Base64
import java.util.concurrent.atomic.AtomicInteger
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertSame
import kotlin.test.assertTrue

private const val ADDRESS = "https://orders.example.com"
private const val ORDERS = "$ADDRESS/orders"

private object TestKeys {
    fun signer(): ZitadelPemSigner = ZitadelPemSigner(pem(), "ES256", null)

    private fun pem(): String {
        val generator = KeyPairGenerator.getInstance("EC")
        generator.initialize(ECGenParameterSpec("secp256r1"))
        val pair = generator.generateKeyPair()
        return "-----BEGIN PRIVATE KEY-----\n" +
            Base64.getMimeEncoder().encodeToString(pair.private.encoded) +
            "\n-----END PRIVATE KEY-----\n"
    }
}

private class Values {
    var scopes: List<ZitadelScope>? = null
    var roles: List<ZitadelRole>? = null
    var callers: List<ZitadelPrincipalKind>? = null
    var verifier: ZitadelTokenVerifier? = null
    var proofs: List<ZitadelProofChecker>? = null

    fun build(): ZitadelProtectedResource.Options =
        ZitadelProtectedResource.Options(
            listOf(ZitadelAudience.of("app")),
            null,
            scopes,
            roles,
            callers,
            verifier,
            proofs,
            false,
        )
}

private class DeniesOf(private val kind: String, private val value: String) : ZitadelDecider {
    override fun answers(): Set<String> = setOf(kind)

    override fun decide(questions: List<ZitadelQuestion>): List<ZitadelAnswer> = questions.map {
        if (it.subject.value == value) ZitadelAnswer.deny("no") else ZitadelAnswer.allow()
    }
}

private class FailsWith(private val kind: String, private val error: RuntimeException) :
    ZitadelDecider {
    override fun answers(): Set<String> = setOf(kind)

    override fun decide(questions: List<ZitadelQuestion>): List<ZitadelAnswer> = throw error
}

private class DPoPCase(
    val name: String,
    val allowBearer: Boolean,
    val expected: Int,
    val says: String?,
)

private fun passes(binds: Boolean, calls: AtomicInteger): ZitadelProofChecker =
    object : ZitadelProofChecker {
        override fun bindsKey(): Boolean = binds

        override fun check(
            request: ZitadelHttpRequest,
            claims: ZitadelClaims,
        ): Map<String, String> {
            calls.incrementAndGet()
            return emptyMap()
        }
    }

private fun without(vararg names: String): MutableMap<String, Any?> {
    val changes = LinkedHashMap<String, Any?>()
    for (name in names) {
        changes[name] = null
    }
    return changes
}

private fun status(result: ZitadelGuardResult): Int =
    if (result is ZitadelRefuse) result.status else 200

private fun refuse(result: ZitadelGuardResult): ZitadelRefuse =
    checkNotNull(result as? ZitadelRefuse)

private fun challenge(result: ZitadelGuardResult): String =
    refuse(result).toResponse().headerValues("www-authenticate").joinToString(", ")

class ResourceTest {
    private val clock = ZitadelFixedClock(1_800_000_000L)
    private val issuer = ZitadelFakeIssuer("https://issuer.example.com", clock)
    private val auth =
        ZitadelAuth(
            ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app").build(),
            ZitadelAuthOptions.builder().http(issuer).clock(clock).build(),
        )
    private val bound: Map<String, Any?> = mapOf("cnf" to mapOf("jkt" to "x"))

    private fun resource(set: (Values) -> Unit = {}): ZitadelProtectedResource {
        val values = Values()
        set(values)
        return auth.resource(ZitadelResourceUrl.of(ADDRESS), values.build())
    }

    private fun claims(changes: Map<String, Any?>): MutableMap<String, Any?> {
        val claims = LinkedHashMap<String, Any?>()
        claims["sub"] = "user-1"
        claims["sid"] = "s"
        claims["auth_time"] = clock.now().epochSecond
        claims["aud"] = "app"
        claims.putAll(changes)
        return claims
    }

    private fun token(changes: Map<String, Any?>, type: String = "at+jwt"): String {
        val all = claims(changes)
        all.values.removeIf { it == null }
        return issuer.sign(all, mapOf("typ" to type))
    }

    private fun call(
        resource: ZitadelProtectedResource,
        authorization: String?,
        url: String = "$ADDRESS/",
    ): ZitadelGuardResult {
        val base = ZitadelHttpRequest.get(url)
        val request =
            if (authorization == null) base else base.withHeader("authorization", authorization)
        return resource.guard().decide(request)
    }

    @Test
    fun answersABoundTokenWithAChecker() {
        for ((binds, expected) in listOf(false to 401, true to 200)) {
            val api = resource { it.proofs = listOf(passes(binds, AtomicInteger())) }
            assertEquals(expected, status(call(api, "Bearer " + token(bound))))
        }
    }

    @Test
    fun needsEveryCheckerThatBindsToAgree() {
        for (bindingFirst in listOf(false, true)) {
            val binding =
                object : ZitadelProofChecker {
                    override fun bindsKey(): Boolean = true

                    override fun check(
                        request: ZitadelHttpRequest,
                        claims: ZitadelClaims,
                    ): Map<String, String> {
                        throw ZitadelAuthException(ZitadelErrorCode.PROOF_INVALID)
                    }
                }
            val ignores = passes(false, AtomicInteger())
            val api = resource {
                it.proofs = if (bindingFirst) listOf(binding, ignores) else listOf(ignores, binding)
            }
            assertEquals(401, status(call(api, "Bearer " + token(bound))))
        }
    }

    private fun deciding(
        decider: ZitadelDecider,
        set: (Values) -> Unit,
    ): ZitadelProtectedResource {
        val deciding =
            ZitadelAuth(
                ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app").build(),
                ZitadelAuthOptions.builder().http(issuer).clock(clock).decider(decider).build(),
            )
        val values = Values()
        values.verifier = ZitadelTokenVerifier { token, _ ->
            ZitadelV4Dialect()
                .principal(
                    ZitadelClaims(
                        mapOf(
                            "sub" to "u",
                            "sid" to "s",
                            "auth_time" to clock.now().epochSecond,
                            "aud" to "app",
                            "urn:zitadel:iam:user:resourceowner:id" to "t",
                            "urn:zitadel:iam:org:project:roles" to
                                mapOf("admin" to mapOf("t" to emptyMap<String, Any?>())),
                            "scope" to "orders:read",
                        ),
                    ),
                    token,
                )
        }
        set(values)
        return deciding.resource(ZitadelResourceUrl.of(ADDRESS), values.build())
    }

    @Test
    fun refusesARoleTheDeciderDenies() {
        val api = deciding(DeniesOf("role", "admin")) { it.roles = listOf(ZitadelRole.of("admin")) }
        assertEquals(403, status(call(api, "Bearer t")))
    }

    @Test
    fun refusesAScopeTheDeciderDenies() {
        val api =
            deciding(DeniesOf("scope", "orders:read")) {
                it.scopes = listOf(ZitadelScope.of("orders:read"))
            }
        val result = call(api, "Bearer t")
        assertEquals(403, status(result))
        assertTrue(challenge(result).contains("insufficient_scope"), challenge(result))
    }

    @Test
    fun answersATemporaryErrorOfTheDeciderAsTheGuardsDo() {
        val failing = FailsWith("role", ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE))
        val api = deciding(failing) { it.roles = listOf(ZitadelRole.of("admin")) }
        assertEquals(503, status(call(api, "Bearer t")))
    }

    @Test
    fun refusesWhenTheDeciderFailsWithAnErrorThatIsNotTemporary() {
        val failing = FailsWith("scope", IllegalStateException("broken"))
        val api = deciding(failing) { it.scopes = listOf(ZitadelScope.of("orders:read")) }
        assertEquals(403, status(call(api, "Bearer t")))
    }

    @Test
    fun attachesTheErrorOfTheDeciderAsTheCauseOfTheRefusal() {
        val error = IllegalStateException("broken")
        val api =
            deciding(FailsWith("scope", error)) {
                it.scopes = listOf(ZitadelScope.of("orders:read"))
            }
        val result = call(api, "Bearer t")
        assertEquals(403, status(result))
        assertSame(error, (result as ZitadelRefuse).cause)
    }

    private fun holding(
        roles: Map<String, Any?>,
        required: List<ZitadelRole>,
    ): ZitadelProtectedResource = resource {
        it.verifier = ZitadelTokenVerifier { token, _ ->
            ZitadelV4Dialect()
                .principal(
                    ZitadelClaims(
                        mapOf(
                            "sub" to "u",
                            "sid" to "s",
                            "auth_time" to clock.now().epochSecond,
                            "aud" to "app",
                            "urn:zitadel:iam:user:resourceowner:id" to "t",
                            "urn:zitadel:iam:org:project:roles" to roles,
                        ),
                    ),
                    token,
                )
        }
        it.roles = required
    }

    @Test
    fun needsEveryRoleOfTheListInTheActiveTeam() {
        val required = listOf(ZitadelRole.of("admin"), ZitadelRole.of("editor"))
        val onlyAdmin = holding(mapOf("admin" to mapOf("t" to emptyMap<String, Any?>())), required)
        assertEquals(403, status(call(onlyAdmin, "Bearer t")))
        val split =
            holding(
                mapOf(
                    "admin" to mapOf("t" to emptyMap<String, Any?>()),
                    "editor" to mapOf("other" to emptyMap<String, Any?>()),
                ),
                required,
            )
        assertEquals(403, status(call(split, "Bearer t")))
        val both =
            holding(
                mapOf(
                    "admin" to mapOf("t" to emptyMap<String, Any?>()),
                    "editor" to mapOf("t" to emptyMap<String, Any?>()),
                ),
                required,
            )
        assertEquals(200, status(call(both, "Bearer t")))
    }

    @Test
    fun refusesARoleOfACallerWithoutAnActiveTeam() {
        val api = resource {
            it.verifier = ZitadelTokenVerifier { token, _ ->
                ZitadelV5Dialect()
                    .principal(
                        ZitadelClaims(
                            mapOf("sub" to "u", "sid" to "s", "roles" to listOf("admin")),
                        ),
                        token,
                    )
            }
            it.roles = listOf(ZitadelRole.of("admin"))
        }
        assertEquals(403, status(call(api, "Bearer t")))
    }

    @Test
    fun needsARoleInTheOwnTeamAndAUser() {
        val api = resource { it.roles = listOf(ZitadelRole.of("r")) }
        assertEquals(403, status(call(api, "Bearer " + token(emptyMap()))))
        val service = without("auth_time", "sid")
        service["sub"] = "s"
        service["client_id"] = "s"
        assertEquals(403, status(call(api, "Bearer " + token(service))))
    }

    @Test
    fun verifiesATokenWithoutAClientId() {
        val api =
            ZitadelAuth(
                    ZitadelAuthConfig.builder().issuer(issuer.issuer()).build(),
                    ZitadelAuthOptions.builder().http(issuer).clock(clock).build(),
                )
                .resource(ZitadelResourceUrl.of(ADDRESS), Values().build())
        assertEquals(200, status(call(api, "Bearer " + token(emptyMap()))))
    }

    @Test
    fun refusesTheTokenWithTheConfigurationStatus() {
        val slashed =
            ZitadelAuth(
                ZitadelAuthConfig.builder().issuer(issuer.issuer() + "/").clientId("app").build(),
                ZitadelAuthOptions.builder().http(issuer).clock(clock).build(),
            )
        val api = slashed.resource(ZitadelResourceUrl.of(ADDRESS), Values().build())
        assertEquals(500, status(call(api, "Bearer " + token(emptyMap()))))
    }

    @Test
    fun publishesItsMetadata() {
        val document = resource { it.scopes = listOf(ZitadelScope.of("a")) }.document().toMap()
        assertEquals(ADDRESS, document["resource"])
        assertEquals(listOf("a"), document["scopes_supported"])
    }

    @Test
    fun takesATokenForThePortlessFormOfAnAddressWithTheDefaultPort() {
        val api =
            auth.resource(
                ZitadelResourceUrl.of("$ADDRESS:443"),
                ZitadelProtectedResource.Options.none(),
            )
        assertEquals(200, status(call(api, "Bearer " + token(mapOf("aud" to ADDRESS)))))
    }

    @Test
    fun refusesAnAddressThatIsNoResource() {
        for (bad in listOf("http://orders.example.com", "nonsense", "$ADDRESS?a=1")) {
            val error = assertFailsWith<ZitadelAuthException> { ZitadelResourceUrl.of(bad) }
            assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code())
        }
    }

    @Test
    fun acceptsOnlyTheConfiguredAudiences() {
        val rows =
            listOf(
                Triple("client", ADDRESS, 401),
                Triple("client", "client", 200),
                Triple(null, ADDRESS, 200),
            )
        for ((listed, audience, expected) in rows) {
            val audiences: List<ZitadelAudience> =
                if (listed == null) emptyList() else listOf(ZitadelAudience.of(listed))
            val api =
                auth.resource(
                    ZitadelResourceUrl.of(ADDRESS),
                    ZitadelProtectedResource.Options(
                        audiences,
                        null,
                        null,
                        null,
                        null,
                        null,
                        null,
                        false,
                    ),
                )
            assertEquals(expected, status(call(api, "Bearer " + token(mapOf("aud" to audience)))))
        }
    }

    @Test
    fun namesTheScopesInThe401() {
        for (sent in listOf(false, true)) {
            val api = resource { it.scopes = listOf(ZitadelScope.of("orders:read")) }
            val result = call(api, if (sent) "Bearer " + token(mapOf("aud" to "x")) else null)
            assertTrue(challenge(result).contains("scope=\"orders:read\""), challenge(result))
        }
    }

    @Test
    fun refusesWithInvalidToken() {
        for (flaw in
            listOf(
                "another audience",
                "an expired token",
                "an ID token",
                "a bound token without a checker",
            )) {
            val sent =
                when (flaw) {
                    "another audience" -> token(mapOf("aud" to "x"))
                    "an expired token" -> token(mapOf("exp" to 1))
                    "an ID token" -> token(emptyMap(), "JWT")
                    else -> token(bound)
                }
            val result = call(resource(), "Bearer $sent")
            assertEquals(401, status(result))
            assertTrue(challenge(result).contains("error=\"invalid_token\""), challenge(result))
        }
    }

    @Test
    fun acceptsTheJWTAccessTokenOfZITADELV4ByItsClaims() {
        val rows =
            listOf(
                "jti without a login trace" to 200,
                "jti with a login trace" to 401,
                "no sid and no jti" to 401,
            )
        for ((claims, expected) in rows) {
            val api = resource {
                it.callers = listOf(ZitadelPrincipalKind.USER, ZitadelPrincipalKind.SERVICE)
            }
            val changes: MutableMap<String, Any?> =
                when (claims) {
                    "jti without a login trace" -> without("sid", "auth_time")
                    "no sid and no jti" -> without("sid")
                    else -> LinkedHashMap()
                }
            if (claims.startsWith("jti")) {
                changes["jti"] = "1"
            }
            assertEquals(expected, status(call(api, "Bearer " + token(changes, "JWT"))))
        }
    }

    @Test
    fun doesNotTakeAV4JWTWithoutALoginTraceForAUser() {
        val changes = without("sid", "auth_time")
        changes["jti"] = "1"
        changes["client_id"] = "web"
        assertEquals(403, status(call(resource(), "Bearer " + token(changes, "JWT"))))
    }

    @Test
    fun doesNotTakeAServiceTokenWithItsOwnUserIDForAUser() {
        val changes = without("sid", "auth_time")
        changes["sub"] = "123"
        changes["client_id"] = "robot"
        assertEquals(403, status(call(resource(), "Bearer " + token(changes))))
    }

    @Test
    fun runsEveryProofChecker() {
        val calls = AtomicInteger()
        call(resource { it.proofs = listOf(passes(false, calls)) }, "Bearer " + token(emptyMap()))
        assertEquals(1, calls.get())
    }

    @Test
    fun acceptsASignedToken() {
        val result = call(resource(), "Bearer " + token(emptyMap()))
        assertIs<ZitadelProceed>(result)
        assertEquals("user-1", result.principal?.id?.value)
    }

    @Test
    fun challengesARequestWithoutAToken() {
        val result = call(resource(), null)
        assertEquals(401, status(result))
        assertEquals(
            "Bearer resource_metadata=\"$ADDRESS/.well-known/oauth-protected-resource\"",
            challenge(result),
        )
    }

    @Test
    fun answersWith400() {
        for (authorization in listOf("Bearer a, Bearer b", "Bearer a b", "DPoP")) {
            assertEquals(400, status(call(resource(), authorization)))
        }
    }

    @Test
    fun takesAnotherSchemeForNoToken() {
        val result = call(resource(), "Basic abc")
        assertEquals(401, status(result))
        assertFalse(challenge(result).contains("error"), challenge(result))
    }

    @Test
    fun refusesATokenInTheQuery() {
        val result = call(resource(), "Bearer " + token(emptyMap()), "$ADDRESS/?access_token=x")
        assertEquals(400, status(result))
    }

    @Test
    fun asksForAMissingScope() {
        val api = resource { it.scopes = listOf(ZitadelScope.of("orders:read")) }
        val result = call(api, "Bearer " + token(emptyMap()))
        assertEquals(403, status(result))
        assertTrue(
            challenge(result).contains("error=\"insufficient_scope\", scope=\"orders:read\""),
            challenge(result),
        )
        assertEquals(200, status(call(api, "Bearer " + token(mapOf("scope" to "orders:read")))))
    }

    @Test
    fun asksTheServerAboutAnOpaqueToken() {
        issuer.answer(
            "/introspect",
            200,
            "{\"active\":true,\"iss\":\"${issuer.issuer()}\",\"aud\":[\"app\"],\"sub\":\"u\"," +
                "\"amr\":[\"pwd\"],\"exp\":${clock.now().epochSecond + 600}}",
        )
        assertEquals(200, status(call(resource(), "Bearer opaque")))
        assertEquals("/introspect", issuer.requests().last().url.path)
    }

    @Test
    fun checksAProofOnceWhenAllUsesTheGuardTwice() {
        val calls = AtomicInteger()
        val api = resource { it.proofs = listOf(passes(true, calls)) }
        val guard = api.guard()
        val all =
            ZitadelAllGuards(
                guard,
                auth.guards().stepUp(ZitadelAssurance(false, null, null), guard),
            )
        all.decide(
            ZitadelHttpRequest.get(ADDRESS).withHeader("authorization", "Bearer " + token(bound)),
        )
        assertEquals(1, calls.get())
    }

    // An API with a DPoP checker, and a client with its key and bound token.
    private inner class DPoPApp(
        allowBearer: Boolean,
        nonce: ZitadelSealer? = null,
        checks: Boolean = true,
        scopes: List<ZitadelScope>? = null,
        maxProofsPerUser: Int? = null,
    ) {
        val sender = ZitadelDPoPSender(TestKeys.signer(), clock)
        val api: ZitadelProtectedResource
        val bearer: String
        val unbound: String

        init {
            val checker =
                ZitadelDPoPChecker(
                    ZitadelReplayGuard(ZitadelMemoryCache(1000, clock)),
                    null,
                    null,
                    nonce,
                    allowBearer,
                    clock,
                    maxProofsPerUser,
                )
            api = resource {
                it.proofs = if (checks) listOf(checker) else null
                it.scopes = scopes
            }
            bearer = token(mapOf("cnf" to mapOf("jkt" to sender.thumbprint())))
            unbound = token(emptyMap())
        }

        // What the server sees: an internal address, and a proof for the given one.
        fun send(
            scheme: String,
            value: String,
            signedFor: String?,
            nonce: String? = null,
        ): ZitadelGuardResult {
            val base = ZitadelHttpRequest.get("http://10.0.0.1:8080/orders")
            val withAuth =
                if (scheme.isEmpty()) base else base.withHeader("authorization", "$scheme $value")
            val request =
                if (signedFor == null) {
                    withAuth
                } else {
                    val proven =
                        sender.prove(
                            ZitadelHttpRequest.get(signedFor),
                            ZitadelAccessToken.of(value),
                            nonce,
                        )
                    withAuth.withHeader("dpop", proven.header("dpop"))
                }
            return api.guard().decide(request)
        }
    }

    @Test
    fun answers() {
        val cases =
            listOf(
                DPoPCase("a proven token", false, 200, null),
                DPoPCase(
                    "the htu of another host",
                    false,
                    401,
                    "DPoP error=\"invalid_dpop_proof\"",
                ),
                DPoPCase("no proof", false, 401, "DPoP error=\"invalid_dpop_proof\""),
                DPoPCase(
                    "no token",
                    false,
                    401,
                    "DPoP resource_metadata=;algs=\"RS256 PS256 ES256 ES384 EdDSA\"",
                ),
                DPoPCase("a stolen token as bearer", false, 401, "DPoP error=\"invalid_token\""),
                DPoPCase(
                    "a stolen token, bearer allowed",
                    true,
                    401,
                    "Bearer error=\"invalid_token\"",
                ),
                DPoPCase(
                    "a bound bearer token with proof",
                    true,
                    401,
                    "Bearer error=\"invalid_token\"",
                ),
                DPoPCase("an unbound token", false, 401, "DPoP error=\"invalid_token\""),
                DPoPCase("an unbound token, bearer allowed", true, 200, null),
                DPoPCase(
                    "an unbound token as DPoP",
                    true,
                    401,
                    "DPoP error=\"invalid_token\";Bearer resource_metadata",
                ),
                DPoPCase(
                    "no token, bearer allowed",
                    true,
                    401,
                    "Bearer resource_metadata;DPoP resource_metadata",
                ),
            )
        for (case in cases) {
            val app = DPoPApp(case.allowBearer)
            val result =
                when (case.name) {
                    "a proven token" -> app.send("DPoP", app.bearer, ORDERS)
                    "the htu of another host" ->
                        app.send("DPoP", app.bearer, "https://evil.example.com/orders")
                    "no proof" -> app.send("DPoP", app.bearer, null)
                    "no token",
                    "no token, bearer allowed" -> app.send("", "", null)
                    "a stolen token as bearer",
                    "a stolen token, bearer allowed" -> app.send("Bearer", app.bearer, null)
                    "a bound bearer token with proof" -> app.send("Bearer", app.bearer, ORDERS)
                    "an unbound token",
                    "an unbound token, bearer allowed" -> app.send("Bearer", app.unbound, null)
                    else -> app.send("DPoP", app.unbound, ORDERS)
                }
            assertEquals(case.expected, status(result), case.name)
            for (text in case.says?.split(";") ?: emptyList()) {
                assertTrue(challenge(result).contains(text), challenge(result))
            }
        }
    }

    @Test
    fun answers429ToAUserWithTooManyUnexpiredProofs() {
        val app = DPoPApp(false, null, true, null, 1)
        app.send("DPoP", app.bearer, ORDERS)
        val response = refuse(app.send("DPoP", app.bearer, ORDERS)).toResponse()
        assertEquals(429, response.status)
        assertEquals("5", response.header("retry-after"))
        assertNull(response.header("www-authenticate"))
    }

    @Test
    fun refusesATokenThatIsBoundToACertificateWhereOnlyDPoPIsChecked() {
        val app = DPoPApp(true)
        val certBound = token(mapOf("cnf" to mapOf("x5t#S256" to "x")))
        assertEquals(401, status(app.send("Bearer", certBound, null)))
    }

    @Test
    fun refusesTheDPoPSchemeOnAnAPIWithoutAChecker() {
        for (unbound in listOf(false, true)) {
            val app = DPoPApp(false, null, false, null)
            val result = app.send("DPoP", if (unbound) app.unbound else app.bearer, ORDERS)
            assertEquals(401, status(result))
            assertTrue(
                challenge(result).startsWith("Bearer error=\"invalid_token\""),
                challenge(result),
            )
        }
    }

    @Test
    fun namesAMissingScope() {
        val app = DPoPApp(false, null, true, listOf(ZitadelScope.of("x")))
        val result = app.send("DPoP", app.bearer, ORDERS)
        assertEquals(403, status(result))
        assertTrue(
            challenge(result).contains("DPoP error=\"insufficient_scope\", scope=\"x\""),
            challenge(result),
        )
    }

    @Test
    fun answers503WhenTheCheckCannotBeDone() {
        val down =
            object : ZitadelCache {
                override fun get(key: String): String? = null

                override fun put(key: String, value: String, lifeSeconds: Long) {}

                override fun addIfAbsent(key: String, lifeSeconds: Long): Boolean =
                    throw IllegalStateException("down")

                override fun addWithinLimit(
                    key: String,
                    lifeSeconds: Long,
                    quota: ZitadelQuota,
                ): ZitadelAddOutcome = throw IllegalStateException("down")
            }
        val sender = ZitadelDPoPSender(TestKeys.signer(), clock)
        val checker =
            ZitadelDPoPChecker(ZitadelReplayGuard(down), null, null, null, false, clock, null)
        val api = resource { it.proofs = listOf(checker) }
        val sentToken = token(mapOf("cnf" to mapOf("jkt" to sender.thumbprint())))
        val request =
            sender.prove(
                ZitadelHttpRequest.get(ORDERS).withHeader("authorization", "DPoP $sentToken"),
                ZitadelAccessToken.of(sentToken),
                null,
            )
        val result = api.guard().decide(request)
        assertEquals(503, status(result))
        assertEquals("", challenge(result))
    }

    @Test
    fun asksForANonceTakesItAndSendsTheNextOne() {
        val nonce = ZitadelSealer(listOf(ZitadelSecret.of(ZitadelFakeUser.TEST_SECRET)))
        val app = DPoPApp(false, nonce, true, null)
        val first = app.send("DPoP", app.bearer, ORDERS)
        assertEquals(401, status(first))
        assertTrue(challenge(first).contains("error=\"use_dpop_nonce\""), challenge(first))
        val asked = refuse(first).toResponse().header("dpop-nonce")
        assertEquals(200, status(app.send("DPoP", app.bearer, ORDERS, asked)))
        clock.advance(Duration.ofSeconds(180))
        val old = app.send("DPoP", app.bearer, ORDERS, asked)
        assertEquals(200, status(old))
        assertIs<ZitadelProceed>(old)
        assertNotNull(old.headers["dpop-nonce"])
    }

    @Test
    fun describes() {
        val rows =
            listOf(
                Triple("a bearer API", false, false),
                Triple("a DPoP API", true, false),
                Triple("an API with both", true, true),
            )
        for ((_, checks, allowBearer) in rows) {
            val document = DPoPApp(allowBearer, null, checks, null).api.document().toMap()
            assertEquals(
                if (checks) listOf("RS256", "PS256", "ES256", "ES384", "EdDSA") else null,
                document["dpop_signing_alg_values_supported"],
            )
            assertEquals(
                if (checks && !allowBearer) true else null,
                document["dpop_bound_access_tokens_required"],
            )
        }
    }

    @Test
    fun leavesTheSignedBodyToTheHandlerBehindAPublicAddress() {
        val signer = TestKeys.signer()
        val api = resource {
            it.proofs = listOf(ZitadelHttpSignatureChecker(listOf(signer.publicKey), clock))
        }
        val sentToken = token(emptyMap())
        val signed =
            ZitadelHttpSignatureSender(signer, null, clock)
                .prove(
                    ZitadelHttpRequest.of("POST", ORDERS)
                        .withHeader("authorization", "Bearer $sentToken")
                        .withBody("order"),
                    ZitadelAccessToken.of(sentToken),
                    null,
                )
        val seen = signed.withUrl(URI.create("http://10.0.0.1:8080/orders"))
        assertEquals(200, status(api.guard().decide(seen)))
        assertEquals("order", String(seen.body, StandardCharsets.UTF_8))
    }
}
