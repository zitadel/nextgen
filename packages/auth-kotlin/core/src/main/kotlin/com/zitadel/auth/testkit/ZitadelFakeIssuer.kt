package com.zitadel.auth.testkit

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Params
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.jose.ZitadelJwt
import com.zitadel.auth.jose.ZitadelJwtExpectation
import com.zitadel.auth.jose.ZitadelPemSigner
import com.zitadel.auth.jose.ZitadelPublicKey
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import java.security.KeyPairGenerator
import java.security.NoSuchAlgorithmException
import java.time.Duration
import java.util.Base64
import java.util.UUID
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicInteger

/**
 * An issuer in memory, for tests. Pass it as the HTTP client: it answers the discovery document,
 * the keys, the authorize, token, introspect and revoke endpoints, and any path that a test sets
 * with [answer]. Its signing key is made new for each instance, so a token of one issuer never
 * verifies with another. It keeps every request it receives.
 */
class ZitadelFakeIssuer(issuer: String, private val clock: ZitadelClock) : ZitadelHttp {
    private val base: String = issuer
    private val signer: ZitadelPemSigner = ZitadelPemSigner(newPem())
    private val answers = ConcurrentHashMap<String, ZitadelHttpResponse>()
    private val sent = ArrayList<ZitadelHttpRequest>()
    private val revokedTokens = ArrayList<String?>()
    private val codes = ConcurrentHashMap<String, String>()
    private val count = AtomicInteger()

    @Volatile
    private var login: Map<String, Any?> =
        mapOf("sub" to "user-1", "auth_time" to 1_767_225_600L, "sid" to "server-session-1")

    /** The URL of the issuer, which is the `iss` claim of every token that it signs. */
    fun issuer(): String = base

    /**
     * A signed access token with the given claims added to the default ones: the issuer, the
     * subject `user-1`, the client `app`, and a lifetime of one hour from the clock. The header is
     * `typ` set to `at+jwt`, unless another header is given.
     */
    fun sign(
        claims: Map<String, Any?>,
        header: Map<String, Any?> = mapOf("typ" to "at+jwt"),
    ): String {
        val now = clock.now().epochSecond
        val all =
            linkedMapOf<String, Any?>(
                "iss" to base,
                "sub" to "user-1",
                "iat" to now,
                "exp" to now + 3600,
                "client_id" to "app",
            )
        all.putAll(claims)
        return ZitadelJwt(clock).sign(all, signer, header)
    }

    /** The client that tokens are issued to. It is always `app`. */
    fun clientId(): String = "app"

    /**
     * Sets the user of the next login. The next code exchange and the next authorization answer
     * carry the claims of this user.
     */
    fun logIn(user: ZitadelFakeUser) {
        login = user.claims()
    }

    /**
     * The tokens that were revoked, in the order of the revoke calls. A revoke call without a
     * `token` parameter records null.
     */
    @Synchronized fun revoked(): List<String?> = revokedTokens.toList()

    /**
     * An access token of a service account, for the given audience. It has the client id as the
     * subject and a unique token id.
     */
    fun serviceToken(clientId: String, audience: String): String {
        val claims =
            linkedMapOf<String, Any?>(
                "sub" to clientId,
                "client_id" to clientId,
                "aud" to audience,
                "jti" to UUID.randomUUID().toString(),
            )
        return sign(claims)
    }

    /**
     * A back-channel logout token for one user, one session, or both. A null value leaves that
     * claim out of the token. The token has the logout event and a lifetime of five minutes.
     */
    fun logoutToken(userId: String?, sessionId: String?): String {
        val now = clock.now().epochSecond
        val claims =
            linkedMapOf<String, Any?>(
                "iss" to base,
                "aud" to clientId(),
                "iat" to now,
                "exp" to now + 300,
            )
        if (userId != null) {
            claims["sub"] = userId
        }
        if (sessionId != null) {
            claims["sid"] = sessionId
        }
        claims["jti"] = UUID.randomUUID().toString()
        claims["events"] =
            mapOf("http://schemas.openid.net/event/backchannel-logout" to emptyMap<String, Any?>())
        return ZitadelJwt(clock).sign(claims, signer, mapOf("typ" to "logout+jwt"))
    }

    /**
     * A signed access token of a user for one audience. A person gets the authentication time and
     * the methods of authentication, and a service gets neither.
     */
    fun token(user: ZitadelFakeUser, audience: String): String {
        val claims = linkedMapOf<String, Any?>()
        claims.putAll(user.claims())
        claims["aud"] = audience
        if (!user.service) {
            claims["auth_time"] = clock.now().epochSecond
            claims["amr"] = if (user.mfa) listOf("pwd", "mfa") else listOf("pwd")
        }
        return sign(claims)
    }

    /**
     * Makes the issuer answer the path with the given status and JSON body, before any built-in
     * answer. It replaces an earlier answer for the same path.
     */
    fun answer(path: String, status: Int, body: String) {
        answers[path] = ZitadelHttpResponse.json(status, body)
    }

    /** The requests that were received, in the order they arrived. */
    @Synchronized fun requests(): List<ZitadelHttpRequest> = sent.toList()

    /**
     * Answers the request. A path that was set with [answer] wins. Otherwise the discovery
     * document, the key set, and the authorize, token, introspect and revoke endpoints answer, and
     * any other path gets a 404.
     */
    override fun send(request: ZitadelHttpRequest, timeout: Duration): ZitadelHttpResponse {
        synchronized(this) {
            sent.add(request)
        }
        val path = request.url.path
        val answer = answers[path]
        if (answer != null) {
            return answer
        }
        if (path.endsWith("/.well-known/openid-configuration")) {
            return ZitadelHttpResponse.json(
                200,
                Json.write(
                    mapOf(
                        "issuer" to base,
                        "authorization_endpoint" to "$base/authorize",
                        "token_endpoint" to "$base/token",
                        "jwks_uri" to "$base/keys",
                        "introspection_endpoint" to "$base/introspect",
                        "revocation_endpoint" to "$base/revoke",
                        "end_session_endpoint" to "$base/logout",
                    ),
                ),
            )
        }
        if (path == "/keys") {
            val key = signer.publicKey
            val jwk = LinkedHashMap<String, Any?>(key.jwk)
            jwk["alg"] = key.algorithm
            key.keyId?.let { jwk["kid"] = it.value }
            return ZitadelHttpResponse.json(200, Json.write(mapOf("keys" to listOf(jwk))))
        }
        return when (path) {
            "/authorize" -> authorize(request)
            "/token" -> exchange(request)
            "/introspect" -> introspect(request)
            "/revoke" -> revoke(request)
            else -> ZitadelHttpResponse.of(404)
        }
    }

    private fun revoke(request: ZitadelHttpRequest): ZitadelHttpResponse {
        val token = form(request).get("token")
        synchronized(this) {
            revokedTokens.add(token)
        }
        return ZitadelHttpResponse.of(200)
    }

    private fun form(request: ZitadelHttpRequest): Params = Params.parse(request.text())

    /** For a browser: it logs the user in at once and sends a code back to the redirect address. */
    private fun authorize(request: ZitadelHttpRequest): ZitadelHttpResponse {
        val query = Params.parse(request.url.rawQuery)
        val target = query.get("redirect_uri")
        if (target == null || !Urls.isSecure(target)) {
            return ZitadelHttpResponse.json(400, Json.write(mapOf("error" to "invalid_request")))
        }
        val back = Urls.parse(target)
        if (back == null || back.rawUserInfo != null || target.contains("#")) {
            return ZitadelHttpResponse.json(400, Json.write(mapOf("error" to "invalid_request")))
        }
        val code = UUID.randomUUID().toString()
        codes[code] = query.get("nonce") ?: ""
        val answer = Params.parse(back.rawQuery)
        answer.set("code", code)
        answer.set("state", query.get("state") ?: "")
        val address = target.substringBefore('?')
        return ZitadelHttpResponse.redirect("$address?$answer")
    }

    private fun exchange(request: ZitadelHttpRequest): ZitadelHttpResponse {
        val form = form(request)
        val grant = form.get("grant_type").toString()
        val service = grant == "client_credentials" || grant.endsWith(":jwt-bearer")
        val resource = form.get("resource")
        val nonce = form.get("code")?.let { codes.remove(it) }
        val number = count.incrementAndGet()
        val access =
            if (service) {
                serviceToken(clientId(), resource ?: clientId())
            } else {
                val token = linkedMapOf<String, Any?>()
                token.putAll(login)
                token["jti"] = number.toString()
                token["aud"] = if (resource == null) clientId() else form.all("resource")
                sign(token)
            }
        val identity = linkedMapOf<String, Any?>()
        identity.putAll(login)
        identity["aud"] = clientId()
        if (nonce != null) {
            identity["nonce"] = nonce
        }
        return ZitadelHttpResponse.json(
            200,
            Json.write(
                mapOf(
                    "access_token" to access,
                    "id_token" to sign(identity),
                    "refresh_token" to "refresh-$number",
                    "token_type" to "Bearer",
                    "expires_in" to 300,
                ),
            ),
        )
    }

    /** Only a token that this server signed, and that has not expired, is active. */
    private fun introspect(request: ZitadelHttpRequest): ZitadelHttpResponse {
        val token = form(request).get("token")
        val answer = LinkedHashMap<String, Any?>()
        try {
            val keys: (String?) -> List<ZitadelPublicKey> = { listOf(signer.publicKey) }
            val verified = ZitadelJwt(clock).verify(token ?: "", keys, ZitadelJwtExpectation.any())
            answer.putAll(verified.values)
            answer["active"] = true
        } catch (e: ZitadelAuthException) {
            answer["active"] = false
        }
        return ZitadelHttpResponse.json(200, Json.write(answer))
    }

    private companion object {
        fun newPem(): String {
            try {
                val generator = KeyPairGenerator.getInstance("RSA")
                generator.initialize(2048)
                val body =
                    Base64.getMimeEncoder()
                        .encodeToString(generator.generateKeyPair().private.encoded)
                return "-----BEGIN PRIVATE KEY-----\n" + body + "\n-----END PRIVATE KEY-----\n"
            } catch (e: NoSuchAlgorithmException) {
                throw IllegalStateException(e)
            }
        }
    }
}
