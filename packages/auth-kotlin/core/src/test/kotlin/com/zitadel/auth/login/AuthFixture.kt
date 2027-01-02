package com.zitadel.auth.login

import com.zitadel.auth.authorize.ZitadelAuthorizeStep
import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.config.ZitadelLifetime
import com.zitadel.auth.credential.ZitadelPublicCredential
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.dialect.ZitadelV4Dialect
import com.zitadel.auth.grant.ZitadelTokenClient
import com.zitadel.auth.identifier.ZitadelClientId
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Params
import com.zitadel.auth.jose.ZitadelJwt
import com.zitadel.auth.jose.ZitadelPemSigner
import com.zitadel.auth.jose.ZitadelPublicKey
import com.zitadel.auth.metadata.ZitadelServerMetadata
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.port.ZitadelMemoryCache
import com.zitadel.auth.port.ZitadelServices
import com.zitadel.auth.session.ZitadelCookieSession
import com.zitadel.auth.session.ZitadelSessions
import java.net.URI
import java.security.KeyPairGenerator
import java.time.Duration
import java.time.Instant
import java.util.Base64

/**
 * The login under test, wired by hand with a fake identity server. The server answers the token
 * endpoint from [Issuer.answer], and signs ID tokens with an RSA key that the login verifies
 * through its key lookup. The clock starts at epoch second 10 000, so tests move it with
 * [Clock.advance].
 */
internal class AuthFixture(
    hooks: List<ZitadelLoginHook>? = null,
    steps: List<ZitadelAuthorizeStep>? = null,
) {
    val clock = Clock(10_000L)
    val issuer = Issuer(clock)
    private val config: ZitadelAuthConfig =
        ZitadelAuthConfig.builder()
            .issuer("https://id.example.com")
            .clientId("app")
            .redirectUrl(CALLBACK)
            .secrets("0123456789abcdef0123456789abcdef")
            .lifetime(3600L, 86400L)
            .build()
    private val services: ZitadelServices =
        ZitadelServices.builder()
            .http(issuer)
            .clock(clock)
            .cache(ZitadelMemoryCache(1000, clock))
            .build()
    private val metadata =
        ZitadelServerMetadata(
            "https://id.example.com",
            "https://id.example.com/authorize",
            "https://id.example.com/token",
            null,
            null,
            "https://id.example.com/revoke",
            null,
            null,
            true,
            false,
            null,
        )
    private val sealer = ZitadelSealer(listOf(ZitadelSecret.of("0123456789abcdef0123456789abcdef")))
    val login: ZitadelLogin =
        ZitadelLogin(
            ZitadelLogin.Parts(
                config,
                services,
                ZitadelV4Dialect(),
                ZitadelTokenClient(
                    { metadata },
                    ZitadelPublicCredential(ZitadelClientId.of("app")),
                    services,
                    ZitadelClientId.of("app"),
                ),
                ZitadelSessions(
                    ZitadelCookieSession(sealer, ZitadelLifetime(3600L, 86400L), clock, true),
                    null,
                    clock,
                    null,
                    null,
                    10L,
                ),
                ZitadelAttemptCookie(sealer, clock, true),
                { metadata },
                { { _: String? -> listOf(issuer.publicKey) } },
                null,
                steps,
                hooks,
                null,
            ),
        )

    /**
     * A login that was started. [answer] builds the callback of this login, and replaces `STATE` in
     * the query with the state of the login.
     */
    internal class Begun(
        val started: ZitadelLogin.Started,
        val params: Params,
        val cookie: String,
    ) {
        fun answer(query: String = "code=c&state=STATE"): ZitadelHttpRequest {
            val named = if (query.contains("iss=")) query else "$query&iss=https://id.example.com"
            return ZitadelHttpRequest.get(
                    CALLBACK + "?" + named.replace("STATE", params.get("state").orEmpty()),
                )
                .withHeader("cookie", cookie)
        }
    }

    /**
     * Starts a login and makes the token endpoint answer with an ID token carrying the nonce of the
     * login.
     */
    fun begin(options: ZitadelLoginStartOptions = ZitadelLoginStartOptions.none()): Begun {
        val started = login.start(null, options)
        val params = Params.parse(URI.create(started.location).rawQuery)
        tokens(params.get("nonce"))
        return Begun(started, params, started.cookies[0].split(";")[0])
    }

    /** Makes the token endpoint answer with an access token and an ID token for the given nonce. */
    fun tokens(nonce: String?) {
        issuer.answer(
            "/token",
            200,
            Json.write(
                mapOf(
                    "access_token" to "opaque",
                    "token_type" to "Bearer",
                    "refresh_token" to "r",
                    "expires_in" to 60,
                    "id_token" to
                        issuer.sign(mapOf("aud" to "app", "sid" to "session-1", "nonce" to nonce)),
                ),
            ),
        )
    }

    /** Whether the login reached the token endpoint. */
    fun exchanged(): Boolean = issuer.requests().any { it.url.path == "/token" }

    /** A clock that the test moves by hand, in whole epoch seconds. */
    internal class Clock(epochSecond: Long) : ZitadelClock {
        private var current: Instant = Instant.ofEpochSecond(epochSecond)

        override fun now(): Instant = current

        fun advance(by: Duration) {
            current = current.plus(by)
        }
    }

    /**
     * The fake identity server. It answers each path with what [answer] set, records every request,
     * and signs ID tokens with an RSA key that it generates when it is created.
     */
    internal class Issuer(private val clock: ZitadelClock) : ZitadelHttp {
        private val signer = ZitadelPemSigner(pem(), "RS256", null)
        private val answers = mutableMapOf<String, ZitadelHttpResponse>()
        private val sent = mutableListOf<ZitadelHttpRequest>()

        val publicKey: ZitadelPublicKey
            get() = signer.publicKey

        override fun send(request: ZitadelHttpRequest, timeout: Duration): ZitadelHttpResponse {
            sent.add(request)
            return answers[request.url.path] ?: ZitadelHttpResponse.of(404)
        }

        /** Makes the path answer with the given status and JSON body. */
        fun answer(path: String, status: Int, body: String) {
            answers[path] = ZitadelHttpResponse.json(status, body)
        }

        /** The requests that were sent, in order. */
        fun requests(): List<ZitadelHttpRequest> = sent.toList()

        /** Signs a token with the default claims of the server, overridden by [extra]. */
        fun sign(extra: Map<String, Any?>): String {
            val now = clock.now().epochSecond
            val claims =
                linkedMapOf<String, Any?>(
                    "iss" to "https://id.example.com",
                    "sub" to "user-1",
                    "client_id" to "app",
                    "auth_time" to now,
                    "sid" to "server-session-1",
                    "iat" to now,
                    "exp" to now + 3600,
                )
            claims.putAll(extra)
            return ZitadelJwt(null, clock, 60L).sign(claims, signer)
        }

        private fun pem(): String {
            val pair =
                KeyPairGenerator.getInstance("RSA").apply { initialize(2048) }.generateKeyPair()
            val body =
                Base64.getMimeEncoder(64, "\n".toByteArray()).encodeToString(pair.private.encoded)
            return "-----BEGIN PRIVATE KEY-----\n" + body + "\n-----END PRIVATE KEY-----\n"
        }
    }

    companion object {
        /** The callback address of every login in these tests. */
        const val CALLBACK = "https://app.example.com/auth/callback"
    }
}
