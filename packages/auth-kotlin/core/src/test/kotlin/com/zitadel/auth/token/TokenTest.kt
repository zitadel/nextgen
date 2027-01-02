package com.zitadel.auth.token

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.auth.ZitadelAuthOptions
import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.credential.ZitadelRefreshToken
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.dialect.ZitadelV4Dialect
import com.zitadel.auth.dialect.ZitadelV5Dialect
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.grant.ZitadelTokenSet
import com.zitadel.auth.identifier.ZitadelProjectId
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Params
import com.zitadel.auth.jose.ZitadelJwt
import com.zitadel.auth.jose.ZitadelPemSigner
import com.zitadel.auth.jose.ZitadelSigner
import com.zitadel.auth.port.ZitadelAddOutcome
import com.zitadel.auth.port.ZitadelCache
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.port.ZitadelMemoryCache
import com.zitadel.auth.port.ZitadelQuota
import com.zitadel.auth.port.ZitadelServices
import com.zitadel.auth.proof.ZitadelDPoPSender
import com.zitadel.auth.proof.ZitadelProofSender
import com.zitadel.auth.session.ZitadelUserSession
import java.io.IOException
import java.security.KeyPairGenerator
import java.security.spec.ECGenParameterSpec
import java.time.Duration
import java.time.Instant
import java.util.Base64
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

private const val RESOURCES_AUDIENCE =
    "[{\"accepted\":true,\"aud\":[\"287456\"],\"dialect\":\"v4\",\"name\":\"v4 with a project\",\"project" +
        "\":\"287456\",\"resource\":\"https://payroll.example.com\"},{\"accepted\":false,\"aud\":[\"https://p" +
        "ayroll.example.com\"],\"dialect\":\"v4\",\"name\":\"v4 with a project, only the resource\",\"project" +
        "\":\"287456\",\"resource\":\"https://payroll.example.com\"},{\"accepted\":true,\"aud\":[\"https://pa" +
        "yroll.example.com\"],\"dialect\":\"v4\",\"name\":\"v4 without a project\",\"resource\":\"https://pay" +
        "roll.example.com\"},{\"accepted\":false,\"aud\":[\"287456\"],\"dialect\":\"v4\",\"name\":\"v4 withou" +
        "t a project, another audience\",\"resource\":\"https://payroll.example.com\"},{\"accepted\":false,\"" +
        "aud\":[\"287456\"],\"dialect\":\"v5\",\"name\":\"v5 ignores the project\",\"project\":\"287456\",\"r" +
        "esource\":\"https://payroll.example.com\"},{\"accepted\":false,\"aud\":[\"https://payroll.example.co" +
        "m/\"],\"dialect\":\"v5\",\"name\":\"a slash is another address\",\"resource\":\"https://payroll.exam" +
        "ple.com\"}]"

private const val PAYROLL = "https://payroll.example.com"
private const val API = "https://api.example.com"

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

private class FixedClock(epochSecond: Long) : ZitadelClock {
    @Volatile private var current: Instant = Instant.ofEpochSecond(epochSecond)

    override fun now(): Instant = current

    fun advance(by: Duration) {
        current = current.plus(by)
    }
}

private class FakeIssuer(private val issuer: String, private val clock: ZitadelClock) :
    ZitadelHttp {
    private val issuerSigner: ZitadelSigner = signer()
    private val answers = ConcurrentHashMap<String, ZitadelHttpResponse>()
    private val requests = ArrayList<ZitadelHttpRequest>()
    private val revoked = ArrayList<String?>()

    fun issuer(): String = issuer

    fun sign(claims: Map<String, Any?>): String = sign(claims, mapOf("typ" to "at+jwt"))

    fun sign(claims: Map<String, Any?>, header: Map<String, Any?>): String {
        val now = clock.now().epochSecond
        val all = LinkedHashMap<String, Any?>()
        all["iss"] = issuer
        all["sub"] = "user-1"
        all["iat"] = now
        all["exp"] = now + 3600
        all["client_id"] = "app"
        all.putAll(claims)
        return ZitadelJwt(clock).sign(all, issuerSigner, header)
    }

    fun answer(path: String, status: Int, body: String) {
        answers[path] = ZitadelHttpResponse.json(status, body)
    }

    @Synchronized fun requests(): List<ZitadelHttpRequest> = requests.toList()

    @Synchronized fun revoked(): List<String?> = revoked.toList()

    override fun send(request: ZitadelHttpRequest, timeout: Duration): ZitadelHttpResponse {
        synchronized(this) {
            requests.add(request)
        }
        val path = request.url.path
        val answered = answers[path]
        if (answered != null) {
            return answered
        }
        if (path.endsWith("/.well-known/openid-configuration")) {
            return ZitadelHttpResponse.json(
                200,
                Json.write(
                    mapOf(
                        "issuer" to issuer,
                        "authorization_endpoint" to "$issuer/authorize",
                        "token_endpoint" to "$issuer/token",
                        "jwks_uri" to "$issuer/keys",
                        "introspection_endpoint" to "$issuer/introspect",
                        "revocation_endpoint" to "$issuer/revoke",
                        "end_session_endpoint" to "$issuer/logout",
                    ),
                ),
            )
        }
        if (path == "/keys") {
            val key = issuerSigner.publicKey
            val jwk = LinkedHashMap<String, Any?>(key.jwk)
            jwk["alg"] = key.algorithm
            key.keyId?.let { jwk["kid"] = it.value }
            return ZitadelHttpResponse.json(200, Json.write(mapOf("keys" to listOf(jwk))))
        }
        if (path == "/revoke") {
            synchronized(this) {
                revoked.add(Params.parse(request.text()).get("token"))
            }
            return ZitadelHttpResponse.of(200)
        }
        return ZitadelHttpResponse.of(404)
    }
}

private class HookedCache(private val inner: ZitadelCache) : ZitadelCache {
    var broken = false
    var beforePut: ((String) -> Unit)? = null

    override fun get(key: String): String? {
        if (broken && key.startsWith("zitadel:token:")) {
            throw IllegalStateException("down")
        }
        return inner.get(key)
    }

    override fun put(key: String, value: String, lifeSeconds: Long) {
        if (broken && key.startsWith("zitadel:token:")) {
            throw IllegalStateException("down")
        }
        val hook = beforePut
        if (hook != null && key.startsWith("zitadel:token:")) {
            beforePut = null
            hook(key)
        }
        inner.put(key, value, lifeSeconds)
    }

    override fun addIfAbsent(key: String, lifeSeconds: Long): Boolean =
        inner.addIfAbsent(key, lifeSeconds)

    override fun addWithinLimit(
        key: String,
        lifeSeconds: Long,
        quota: ZitadelQuota,
    ): ZitadelAddOutcome = inner.addWithinLimit(key, lifeSeconds, quota)
}

class TokenTest {
    private val clock = FixedClock(1_800_000_000L)
    private val issuer = FakeIssuer("https://zitadel.example.com", clock)
    private val cache = HookedCache(ZitadelMemoryCache(1000, clock))

    private fun auth(v5: Boolean): ZitadelAuth =
        ZitadelAuth(
            ZitadelAuthConfig.builder()
                .issuer(issuer.issuer())
                .clientId("app")
                .redirectUrl("https://app.example.com/auth/callback")
                .secrets("0123456789abcdef0123456789abcdef")
                .lifetime(3600, 86400)
                .build(),
            ZitadelAuthOptions.builder()
                .http(issuer)
                .clock(clock)
                .dialect(if (v5) ZitadelV5Dialect() else ZitadelV4Dialect())
                .build(),
        )

    private fun hooked(): ZitadelAuth =
        ZitadelAuth(
            ZitadelAuthConfig.builder()
                .issuer(issuer.issuer())
                .clientId("app")
                .redirectUrl("https://app.example.com/auth/callback")
                .secrets("0123456789abcdef0123456789abcdef")
                .lifetime(3600, 86400)
                .build(),
            ZitadelAuthOptions.builder().http(issuer).clock(clock).cache(cache).build(),
        )

    private fun set(): ZitadelTokenSet =
        ZitadelTokenSet(
            ZitadelAccessToken.of("access"),
            null,
            ZitadelRefreshToken.of("refresh"),
            null,
            emptyList(),
        )

    private fun session(refresh: String?, project: String?): ZitadelUserSession {
        val resources = LinkedHashMap<ZitadelResourceUrl, ZitadelProjectId?>()
        resources[ZitadelResourceUrl.of(PAYROLL)] = project?.let { ZitadelProjectId.of(it) }
        return ZitadelUserSession.builder()
            .id("s1")
            .userId("ada")
            .tokens(
                ZitadelTokenSet(
                    ZitadelAccessToken.of("access"),
                    null,
                    refresh?.let { ZitadelRefreshToken.of(it) },
                    null,
                    emptyList(),
                ),
            )
            .requestedResources(resources)
            .createdAt(clock.now())
            .lastUsed(clock.now())
            .clock(clock)
            .build()
    }

    private fun answering(access: String) {
        issuer.answer(
            "/token",
            200,
            Json.write(
                mapOf(
                    "access_token" to access,
                    "token_type" to "Bearer",
                    "expires_in" to 3600,
                    "refresh_token" to "rotated",
                ),
            ),
        )
    }

    @Test
    fun resourceAudiences() {
        for (one in Json.list(Json.parse(RESOURCES_AUDIENCE))) {
            val c = Json.map(one)
            val resource = ZitadelResourceUrl.of(Json.text(c["resource"]) ?: "")
            val projects = LinkedHashMap<ZitadelResourceUrl, ZitadelProjectId?>()
            projects[resource] = c["project"]?.let { ZitadelProjectId.of(Json.text(it) ?: "") }
            val zitadelSession =
                ZitadelUserSession.builder()
                    .id("s1")
                    .userId("ada")
                    .tokens(set())
                    .requestedResources(projects)
                    .createdAt(clock.now())
                    .lastUsed(clock.now())
                    .clock(clock)
                    .build()
            issuer.answer(
                "/token",
                200,
                Json.write(
                    mapOf(
                        "access_token" to issuer.sign(mapOf("aud" to c["aud"])),
                        "token_type" to "Bearer",
                        "expires_in" to 300,
                    ),
                ),
            )
            val zitadel = auth("v5" == c["dialect"])
            var accepted = true
            try {
                zitadel.tokens().accessTokenFor(zitadelSession, resource)
            } catch (e: ZitadelResourceTokenException) {
                accepted = false
            } catch (e: ZitadelAuthException) {
                assertEquals("token_invalid", e.code().wire(), Json.text(c["name"]))
                accepted = false
            }
            assertEquals(c["accepted"], accepted, Json.text(c["name"]))
        }
    }

    @Test
    fun anInterruptedWaiterLeavesTheFetchForTheOthers() {
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val requests = AtomicInteger()
        val slow = ZitadelHttp { request, timeout ->
            if (request.url.path.endsWith("/token")) {
                requests.incrementAndGet()
                entered.countDown()
                try {
                    release.await()
                } catch (e: InterruptedException) {
                    throw IOException(e)
                }
            }
            issuer.send(request, timeout)
        }
        val zitadel =
            ZitadelAuth(
                ZitadelAuthConfig.builder()
                    .issuer(issuer.issuer())
                    .clientId("app")
                    .redirectUrl("https://app.example.com/auth/callback")
                    .secrets("0123456789abcdef0123456789abcdef")
                    .lifetime(3600, 86400)
                    .build(),
                ZitadelAuthOptions.builder().http(slow).clock(clock).build(),
            )
        answering(issuer.sign(mapOf("aud" to "a", "jti" to "1")))
        val source = zitadel.tokens().service(null, ZitadelResourceUrl.of(API), null, null)
        val interrupted = AtomicReference<RuntimeException>()
        val first = Thread {
            try {
                source.token()
            } catch (e: RuntimeException) {
                interrupted.set(e)
            }
        }
        first.start()
        assertTrue(entered.await(5, TimeUnit.SECONDS))
        first.interrupt()
        first.join(5_000)
        assertEquals(
            ZitadelErrorCode.TRY_AGAIN,
            (interrupted.get() as? ZitadelAuthException)?.code(),
        )
        val token = AtomicReference<String>()
        val second = Thread { token.set(source.token().reveal()) }
        second.start()
        release.countDown()
        second.join(5_000)
        assertNotNull(token.get())
        assertEquals(1, requests.get())
    }

    @Test
    fun aConsentRefusalKeepsTheLinkAndTheCause() {
        issuer.answer(
            "/token",
            400,
            Json.write(
                mapOf(
                    "error" to "consent_required",
                    "consent_url" to "https://zitadel.example.com/consent?id=1",
                    "cause" to "terms",
                ),
            ),
        )
        val source = auth(false).tokens().service(null, ZitadelResourceUrl.of(API), null, null)
        val error = assertFailsWith<ZitadelAuthException> { source.token() }
        assertEquals("https://zitadel.example.com/consent?id=1", error.consentUrl())
        assertEquals("terms", error.consentCause())
        assertFalse(error.message.orEmpty().contains("https://"))
    }

    @Test
    fun serviceTokensAreCachedUntilTheyExpire() {
        val tokens = auth(false).tokens()
        val resource = ZitadelResourceUrl.of(API)
        answering(issuer.sign(mapOf("aud" to "a", "jti" to "1")))
        val source = tokens.service(null, resource, null, null)
        val first = source.token().reveal()
        answering(issuer.sign(mapOf("aud" to "a", "jti" to "2")))
        assertEquals(first, source.token().reveal())
        assertEquals(first, tokens.service(null, resource, null, null).token().reveal())
        clock.advance(Duration.ofHours(2))
        assertNotEquals(first, source.token().reveal())
    }

    @Test
    fun theSourcesKeptAreBounded() {
        val tokens = auth(false).tokens()
        for (i in 0..300) {
            tokens.service(listOf(ZitadelScope.of("scope:$i")), null, null, null)
        }
        assertEquals(256, tokens.sourceCount())
    }

    @Test
    fun assertionAndRevoke() {
        val tokens = auth(false).tokens()
        val assertionSigner = signer()
        answering("assertion-token")
        assertEquals(
            "assertion-token",
            tokens.assertion("robot", assertionSigner, null, null, null).token().reveal(),
        )
        assertFailsWith<ZitadelAuthException> {
            tokens.assertion("", assertionSigner, null, null, null)
        }
        issuer.answer("/revoke", 200, "{}")
        val before = issuer.requests().size
        try {
            tokens.revoke(ZitadelRefreshToken.of("r"))
        } catch (e: ZitadelAuthException) {
            assertEquals("server_refused", e.code().wire())
            assertEquals(before, issuer.requests().size)
        }
    }

    @Test
    fun anAssertionTokenBelongsToItsSigner() {
        val tokens = auth(false).tokens()
        answering("first")
        assertEquals(
            "first",
            tokens.assertion("robot", signer(), null, null, null).token().reveal(),
        )
        answering("second")
        assertEquals(
            "second",
            tokens.assertion("robot", signer(), null, null, null).token().reveal(),
        )
    }

    @Test
    fun accessTokenForAnotherAPI() {
        val tokens = auth(false).tokens()
        val resource = ZitadelResourceUrl.of(PAYROLL)
        assertEquals(
            "login_required",
            assertFailsWith<ZitadelAuthException> {
                    tokens.accessTokenFor(session(null, null), resource)
                }
                .code()
                .wire(),
        )
        issuer.answer("/token", 400, "{\"error\":\"invalid_grant\"}")
        assertEquals(
            "renewal_refused",
            assertFailsWith<ZitadelAuthException> {
                    tokens.accessTokenFor(session("unknown", null), resource)
                }
                .code()
                .wire(),
        )
        val held =
            session("r", null)
                .toBuilder()
                .resourceTokens(
                    mapOf(
                        resource to
                            ZitadelTokenSet(
                                ZitadelAccessToken.of("payroll"),
                                clock.now().plusSeconds(3600),
                                null,
                                null,
                                emptyList(),
                            ),
                    ),
                )
                .build()
        assertEquals(
            "payroll",
            tokens.accessTokenFor(held, resource).resourceTokens()[resource]?.accessToken?.reveal(),
        )
    }

    @Test
    fun accessTokenForRefusesAResourceThatTheLoginDidNotAskFor() {
        val tokens = auth(false).tokens()
        for (other in listOf("https://other.example.com", "$PAYROLL/")) {
            val failure =
                assertFailsWith<ZitadelAuthException> {
                    tokens.accessTokenFor(session("r", null), ZitadelResourceUrl.of(other))
                }
            assertEquals("config_invalid", failure.code().wire())
        }
    }

    @Test
    fun accessTokenForChecksTheAudienceOfANewToken() {
        data class Case(
            val name: String,
            val project: String?,
            val token: String,
            val refused: Boolean,
        )

        val cases =
            listOf(
                Case("resource", null, issuer.sign(mapOf("aud" to listOf(PAYROLL))), false),
                Case(
                    "other resource",
                    null,
                    issuer.sign(mapOf("aud" to "https://other.example.com")),
                    true,
                ),
                Case("no audience", null, issuer.sign(mapOf("sub" to "ada")), true),
                Case("project", "287456", issuer.sign(mapOf("aud" to listOf("287456"))), false),
                Case(
                    "other project",
                    "287456",
                    issuer.sign(mapOf("aud" to listOf(PAYROLL, "1"))),
                    true,
                ),
                Case("opaque", null, "opaque-token", false),
            )
        for (c in cases) {
            answering(c.token)
            val resource = ZitadelResourceUrl.of(PAYROLL)
            var refused = false
            val next =
                try {
                    auth(false).tokens().accessTokenFor(session("r-${c.name}", c.project), resource)
                } catch (e: ZitadelResourceTokenException) {
                    refused = true
                    assertEquals("token_invalid", e.code().wire(), c.name)
                    e.session()
                }
            assertEquals(c.refused, refused, c.name)
            assertEquals(c.token, next.tokens().accessToken.reveal(), c.name)
            assertEquals(!c.refused, next.resourceTokens().containsKey(resource), c.name)
            assertEquals("rotated", next.tokens().refreshToken?.reveal(), c.name)
        }
    }

    @Test
    fun onlyZitadelV4NamesTheProjectAndReplacesTheAccessToken() {
        val access = issuer.sign(mapOf("aud" to listOf(PAYROLL)))
        answering(access)
        val next =
            auth(true)
                .tokens()
                .accessTokenFor(session("r", "287456"), ZitadelResourceUrl.of(PAYROLL))
        assertEquals("access", next.tokens().accessToken.reveal())
        assertEquals(
            access,
            next.resourceTokens()[ZitadelResourceUrl.of(PAYROLL)]?.accessToken?.reveal(),
        )
    }

    @Test
    fun aResourceWithoutAGrantOnNextgenNeedsALogin() {
        data class Case(val v5: Boolean, val refusal: String, val code: String, val login: Boolean)

        val cases =
            listOf(
                Case(true, "invalid_target", "login_required", true),
                Case(true, "invalid_scope", "server_refused", false),
                Case(false, "invalid_target", "server_refused", false),
            )
        for (c in cases) {
            issuer.answer("/token", 400, "{\"error\":\"${c.refusal}\"}")
            val zitadel = auth(c.v5)
            val error =
                assertFailsWith<ZitadelAuthException> {
                    zitadel
                        .tokens()
                        .accessTokenFor(session("r0", null), ZitadelResourceUrl.of(PAYROLL))
                }
            assertEquals(c.code, error.code().wire(), c.refusal)
            assertEquals(c.login, error.loginUrl() != null, c.refusal)
            if (c.login) {
                assertTrue(
                    error
                        .loginUrl()
                        .toString()
                        .contains("resource=https%3A%2F%2Fpayroll.example.com"),
                    error.loginUrl().toString(),
                )
            }
        }
    }

    @Test
    fun boundTokensAreNotSharedBetweenKeys() {
        val client = auth(false).tokenClient()
        val services = ZitadelServices.builder().http(issuer).clock(clock).build()
        val sealer = ZitadelSealer(listOf(ZitadelSecret.of("0123456789abcdef".repeat(2))))
        val calls = AtomicInteger()
        val tokenFor: (ZitadelProofSender?) -> String = { sender ->
            answering("token-" + calls.incrementAndGet())
            ZitadelTokens(
                    ZitadelTokens.Settings(
                        client,
                        services,
                        "app",
                        sealer,
                        null,
                        true,
                        issuer.issuer(),
                        sender,
                        null,
                        null,
                    ),
                )
                .service()
                .token()
                .reveal()
        }
        val first = ZitadelDPoPSender(signer())
        val second = ZitadelDPoPSender(signer())
        val bearer = tokenFor(null)
        val bound = tokenFor(first)
        assertNotEquals(bearer, bound)
        assertNotEquals(bound, tokenFor(second))
        assertEquals(bound, tokenFor(first))
        assertEquals(bearer, tokenFor(null))
    }

    @Test
    fun serviceTokensOfTwoIssuersDoNotShareOneCache() {
        val client = auth(false).tokenClient()
        val services =
            ZitadelServices.builder()
                .http(issuer)
                .clock(clock)
                .cache(ZitadelMemoryCache(1000, clock))
                .build()
        val sealer = ZitadelSealer(listOf(ZitadelSecret.of("0123456789abcdef".repeat(2))))
        val resource = ZitadelResourceUrl.of(API)
        answering("token-first")
        val first =
            ZitadelTokens(
                    ZitadelTokens.Settings(
                        client,
                        services,
                        "app",
                        sealer,
                        null,
                        true,
                        "https://first.example.com",
                        null,
                        null,
                        null,
                    ),
                )
                .service(null, resource, null, null)
                .token()
                .reveal()
        answering("token-second")
        val second =
            ZitadelTokens(
                    ZitadelTokens.Settings(
                        client,
                        services,
                        "app",
                        sealer,
                        null,
                        true,
                        "https://second.example.com",
                        null,
                        null,
                        null,
                    ),
                )
                .service(null, resource, null, null)
                .token()
                .reveal()
        assertEquals("token-first", first)
        assertEquals("token-second", second)
    }

    @Test
    fun aRevokedTokenLeavesTheSourceAndTheCache() {
        val tokens = hooked().tokens()
        val source = tokens.service()
        answering("at-1")
        val first = source.token()
        tokens.revoke(ZitadelAccessToken.of("other"))
        assertEquals("at-1", hooked().tokens().service().token().reveal())
        tokens.revoke(first)
        answering("at-2")
        assertEquals("at-2", hooked().tokens().service().token().reveal())
        assertEquals("at-2", source.token().reveal())
    }

    @Test
    fun aTokenIsRevokedAtTheServerThoughTheCacheFails() {
        val tokens = hooked().tokens()
        answering("at-1")
        val first = tokens.service().token()
        cache.broken = true
        tokens.revoke(first)
        assertEquals(listOf("at-1"), issuer.revoked())
    }

    @Test
    fun aTokenRevokedWhileItIsCachedDoesNotStayThere() {
        val tokens = hooked().tokens()
        answering("at-1")
        val stored = ArrayList<String>()
        cache.beforePut = { key ->
            stored.add(key)
            tokens.revoke(ZitadelAccessToken.of("at-1"))
        }
        tokens.service().token()
        assertEquals("", cache.get(stored[0]))
    }
}
