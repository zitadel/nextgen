package com.zitadel.auth.login

import com.zitadel.auth.authorize.ZitadelAssurance
import com.zitadel.auth.authorize.ZitadelAssuranceStep
import com.zitadel.auth.authorize.ZitadelAuthorizeAnswer
import com.zitadel.auth.authorize.ZitadelAuthorizeRequest
import com.zitadel.auth.authorize.ZitadelAuthorizeStep
import com.zitadel.auth.authorize.ZitadelIssuerStep
import com.zitadel.auth.authorize.ZitadelPkceStep
import com.zitadel.auth.authorize.ZitadelResourceStep
import com.zitadel.auth.authorize.ZitadelStateStep
import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.dialect.ZitadelDialect
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.grant.ZitadelCodeGrant
import com.zitadel.auth.grant.ZitadelTokenClient
import com.zitadel.auth.grant.ZitadelTokenSet
import com.zitadel.auth.identifier.ZitadelProjectId
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Params
import com.zitadel.auth.jose.ZitadelClaims
import com.zitadel.auth.jose.ZitadelJwt
import com.zitadel.auth.jose.ZitadelJwtExpectation
import com.zitadel.auth.jose.ZitadelPublicKey
import com.zitadel.auth.metadata.ZitadelServerMetadata
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelServices
import com.zitadel.auth.session.ZitadelSessions
import com.zitadel.auth.session.ZitadelUserSession
import com.zitadel.auth.telemetry.ZitadelAttributes
import java.net.URI
import java.time.Instant

/**
 * The OpenID Connect login with PKCE. [start] sends the browser to the server with a new state,
 * nonce and verifier, and keeps them in the attempt cookie. [finish] takes the browser back, checks
 * the answer against the attempt, exchanges the code, verifies the ID token, and opens a session. A
 * failed check is refused with the error code of the check, and no token reaches the caller on a
 * refused login.
 */
class ZitadelLogin(
    private val parts: Parts,
) {
    /**
     * Starts a login. The result holds the address to send the browser to and the cookies to set,
     * which keep the new attempt beside the attempts already in the request. A request that is null
     * starts with no attempts. A null options value means no options.
     */
    fun start(request: ZitadelHttpRequest?, options: ZitadelLoginStartOptions?): Started {
        val start = options ?: ZitadelLoginStartOptions.none()
        val redirectUrl = redirectUrl()
        val web = web()
        val prepared =
            parts.services.telemetry.observe(
                ZitadelAttributes.SPAN_LOGIN_START,
                mutableMapOf<String, Any>(),
            ) {
                prepare(start, redirectUrl)
            }
        val attempts =
            ArrayList<ZitadelLoginAttempt>(
                if (request == null) emptyList() else web.attempts.read(request),
            )
        attempts.add(prepared.attempt)
        return Started(prepared.location.toString(), listOf(web.attempts.write(attempts)))
    }

    /**
     * Builds the authorization request of a login without any cookie. It adds the scopes, the steps
     * of the login and the steps of the configuration, and refuses a configuration whose extra
     * steps replace a reserved parameter. The attempt it returns holds the state, nonce and
     * verifier of the request.
     */
    fun prepare(start: ZitadelLoginStartOptions, redirectUrl: String): Prepared {
        val config = parts.config
        val metadata = parts.metadata()
        val endpoint =
            metadata.authorizationEndpoint
                ?: throw ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED)
        val resources: List<ZitadelResourceUrl> = start.resources ?: emptyList()
        val projects: Map<ZitadelResourceUrl, ZitadelProjectId> = start.projects ?: emptyMap()
        if (!resources.containsAll(projects.keys)) {
            throw ZitadelAuthException.config("projects")
        }
        val scopes = LinkedHashSet<String>()
        scopes.add("openid")
        val configured = config.scopes
        if (configured.isNullOrEmpty()) {
            scopes.add("offline_access")
        } else {
            configured.forEach { scopes.add(it.value) }
        }
        start.scopes?.forEach { scopes.add(it.value) }
        parts.dialect
            .scopes(start.team, start.idpHint, resources.mapNotNull { projects[it] })
            .forEach { scopes.add(it.value) }
        val params = Params()
        params.add("response_type", "code")
        params.add("client_id", config.requireClientId().value)
        params.add("redirect_uri", redirectUrl)
        params.add("scope", scopes.joinToString(" "))
        val loginHint = start.loginHint
        if (!loginHint.isNullOrEmpty()) {
            params.set("login_hint", loginHint)
        }
        val locales = start.uiLocales
        if (!locales.isNullOrEmpty()) {
            params.set("ui_locales", locales.joinToString(" "))
        }
        val prompt = start.prompt
        if (prompt != null) {
            params.set("prompt", prompt.wire())
        }
        var request = ZitadelAuthorizeRequest(params, null, null, null)
        for (step in steps(start)) {
            request = step.prepare(request)
        }
        val held = request.params
        val kept = RESERVED.map { held.all(it) }
        for (step in extra()) {
            request = step.prepare(request)
        }
        val sent = request.params
        if (RESERVED.map { sent.all(it) } != kept) {
            throw ZitadelAuthException.config("authorizeSteps")
        }
        val location = URI.create(endpoint + (if (endpoint.contains("?")) "&" else "?") + sent)
        val attempt =
            ZitadelLoginAttempt(
                request.state,
                request.nonce,
                request.verifier,
                ZitadelReturnTo.resolve(start.returnTo, redirectUrl, fallback()),
                Math.floorDiv(parts.services.clock.now().toEpochMilli(), 1000L),
                start.team?.value,
                start.assurance,
                start.resources?.map { it.value },
                sent.get("scope").toString().split(" ").dropLastWhile { it.isEmpty() },
                if (start.projects == null) null else wire(projects),
            )
        return Prepared(location, attempt)
    }

    /**
     * Finishes a login from the callback. The attempt with the state of the callback is looked up
     * in the attempt cookie, and the login is accepted against it. The session is saved, and the
     * attempt is removed from the cookie. The return path is kept only when it stays on this site.
     */
    fun finish(request: ZitadelHttpRequest): ZitadelLoginResult =
        parts.services.telemetry.observe(
            ZitadelAttributes.SPAN_LOGIN_CALLBACK,
            mutableMapOf<String, Any>(),
        ) {
            val redirectUrl = redirectUrl()
            val web = web()
            val params = Params.parse(request.url.rawQuery)
            val list = web.attempts.read(request)
            val attempt =
                list.firstOrNull { it.state != null && it.state == params.get("state") }
                    ?: throw ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID)
            val session = accept(params, attempt, redirectUrl).session
            val cookies = ArrayList(web.sessions.save(session))
            cookies.add(web.attempts.write(list.filter { it !== attempt }))
            ZitadelLoginResult(
                session,
                cookies,
                ZitadelReturnTo.resolve(attempt.returnTo, redirectUrl, fallback()),
            )
        }

    /**
     * Accepts the answer of the server to an attempt. The steps check the state, the issuer and the
     * verifier, and a refusal from the server or a missing code is refused. The code is exchanged
     * once; a second answer to the same state is refused with `callback_invalid`. The ID token must
     * carry the nonce of the attempt, the assurance and team that were asked for, and the hooks run
     * last.
     */
    fun accept(params: Params, attempt: ZitadelLoginAttempt, redirectUrl: String): Accepted {
        val metadata = parts.metadata()
        var answer =
            ZitadelAuthorizeAnswer(
                params,
                attempt.state,
                attempt.nonce,
                attempt.verifier,
                metadata.issuer,
                metadata.authorizationResponseIssParameterSupported,
            )
        for (step in steps(ZitadelLoginStartOptions.none())) {
            answer = step.accept(answer)
        }
        for (step in extra()) {
            answer = step.accept(answer)
        }
        val refused = params.get("error")
        if (refused != null) {
            throw ZitadelAuthException(
                ZitadelErrorCode.LOGIN_REFUSED,
                null,
                null,
                null,
                refused,
                params.get("error_description"),
                null,
            )
        }
        val code = params.get("code")
        if (code.isNullOrEmpty()) {
            throw ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID)
        }
        val state = attempt.state ?: throw ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID)
        val verifier =
            attempt.verifier ?: throw ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID)
        val once = "zitadel:attempt:" + Bytes.sha256Url(state)
        if (!parts.services.cache.addIfAbsent(once, ZitadelAttemptCookie.SECONDS)) {
            throw ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID)
        }
        val fetched: ZitadelTokenSet =
            try {
                parts.tokenClient.request(
                    ZitadelCodeGrant(
                        code,
                        verifier,
                        redirectUrl,
                        attempt.resources?.map { ZitadelResourceUrl.of(it) } ?: emptyList(),
                    ),
                )
            } catch (e: RuntimeException) {
                try {
                    parts.services.cache.put(once, "", 1L)
                } catch (ignored: RuntimeException) {}
                throw e
            }
        var set = fetched
        val scopes = attempt.scopes
        if (set.scopes.isEmpty() && scopes != null) {
            set =
                ZitadelTokenSet(
                    set.accessToken,
                    set.expiresAt,
                    set.refreshToken,
                    set.idToken,
                    scopes.filter { it.isNotEmpty() }.map { ZitadelScope.of(it) },
                )
        }
        var session = newSession(set, attempt.nonce, metadata)
        checkAsked(session, attempt)
        val requestedResources = attempt.resources
        if (!requestedResources.isNullOrEmpty()) {
            val requested = LinkedHashMap<ZitadelResourceUrl, ZitadelProjectId?>()
            for (one in requestedResources) {
                val project = attempt.projects?.get(one)
                requested[ZitadelResourceUrl.of(one)] = project?.let { ZitadelProjectId.of(it) }
            }
            session = session.toBuilder().requestedResources(requested).build()
        }
        for (hook in parts.hooks ?: emptyList()) {
            session = runHook(hook, session)
        }
        return Accepted(set, session)
    }

    private fun runHook(hook: ZitadelLoginHook, session: ZitadelUserSession): ZitadelUserSession {
        val next: ZitadelUserSession? =
            try {
                hook.afterLogin(session)
            } catch (e: ZitadelAuthException) {
                if (e.code() == ZitadelErrorCode.LOGIN_REFUSED) {
                    throw e
                }
                throw ZitadelAuthException(ZitadelErrorCode.LOGIN_REFUSED, e)
            } catch (e: RuntimeException) {
                throw ZitadelAuthException(ZitadelErrorCode.LOGIN_REFUSED, e)
            }
        if (
            next == null ||
                next.userId() != session.userId() ||
                next.serverSessionId() != session.serverSessionId() ||
                next.tokens() !== session.tokens()
        ) {
            throw ZitadelAuthException.config("loginHooks")
        }
        return next
    }

    private fun newSession(
        set: ZitadelTokenSet,
        nonce: String?,
        metadata: ZitadelServerMetadata,
    ): ZitadelUserSession {
        val idToken = set.idToken ?: throw ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID)
        val jwt = parts.jwt ?: ZitadelJwt(null, parts.services.clock, parts.config.leeway())
        val claims: ZitadelClaims =
            jwt.verify(
                idToken.reveal(),
                parts.keys(),
                ZitadelJwtExpectation.of(metadata.issuer, parts.config.requireClientId().value),
            )
        if (nonce == null || nonce != claims.get("nonce")) {
            throw ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID)
        }
        val azp = claims.get("azp")
        if (claims.values.containsKey("azp") && parts.config.requireClientId().value != azp) {
            throw ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID)
        }
        val principal = parts.dialect.principal(claims)
        val kept = claims.values.filterKeys { it !in DROPPED_CLAIMS }
        val now: Instant = parts.services.clock.now()
        return ZitadelUserSession.builder()
            .id(ZitadelAuthorizeRequest.random(parts.services.random))
            .userId(principal.id.value)
            .serverSessionId(claims.get("sid") as? String)
            .team(principal.team)
            .authTime(principal.authTime)
            .acr(principal.acr)
            .amr(principal.amr)
            .claims(kept)
            .tokens(set)
            .createdAt(now)
            .lastUsed(now)
            .clock(parts.services.clock)
            .build()
    }

    private fun checkAsked(session: ZitadelUserSession, attempt: ZitadelLoginAttempt) {
        val team = attempt.team
        if (team != null && session.team()?.value != team) {
            throw ZitadelAuthException(ZitadelErrorCode.LOGIN_REFUSED)
        }
        val assurance: ZitadelAssurance? = attempt.assurance
        if (
            assurance != null &&
                !assurance.met(
                    session.acr(),
                    session.amr(),
                    session.authTime(),
                    parts.services.clock.now(),
                    parts.config.leeway(),
                    mfaValues(),
                )
        ) {
            throw ZitadelAuthException(ZitadelErrorCode.ASSURANCE_REQUIRED)
        }
    }

    private fun steps(start: ZitadelLoginStartOptions): List<ZitadelAuthorizeStep> {
        val out =
            mutableListOf<ZitadelAuthorizeStep>(
                ZitadelStateStep(parts.services.random),
                ZitadelPkceStep(parts.services.random),
                ZitadelIssuerStep(),
            )
        val resources = start.resources
        if (!resources.isNullOrEmpty()) {
            out.add(ZitadelResourceStep(resources))
        }
        val assurance = start.assurance
        if (assurance != null) {
            out.add(ZitadelAssuranceStep(assurance, mfaValues()))
        }
        return out
    }

    private fun extra(): List<ZitadelAuthorizeStep> = parts.steps ?: emptyList()

    private fun mfaValues(): List<String> = parts.mfaAcrValues ?: listOf("mfa")

    private fun fallback(): String = parts.config.defaultReturnTo ?: "/"

    private fun web(): Web {
        val sessions = parts.sessions
        val attempts = parts.attempts
        if (sessions == null || attempts == null) {
            throw ZitadelAuthException.config("secrets")
        }
        return Web(sessions, attempts)
    }

    private fun redirectUrl(): String =
        parts.config.redirectUrl ?: throw ZitadelAuthException.config("redirectUrl")

    private fun wire(projects: Map<ZitadelResourceUrl, ZitadelProjectId>): Map<String, String> =
        projects.entries.associate { it.key.value to it.value.value }

    /**
     * What the login uses. The sessions, the attempt cookie, the JWT verifier, and the lists of
     * extra steps, hooks and ACR values may be null. The [metadata] and [keys] suppliers are asked
     * on each use, so the server metadata may be refreshed while the login runs.
     */
    class Parts(
        val config: ZitadelAuthConfig,
        val services: ZitadelServices,
        val dialect: ZitadelDialect,
        val tokenClient: ZitadelTokenClient,
        val sessions: ZitadelSessions?,
        val attempts: ZitadelAttemptCookie?,
        val metadata: () -> ZitadelServerMetadata,
        val keys: () -> (String?) -> List<ZitadelPublicKey>,
        val jwt: ZitadelJwt?,
        val steps: List<ZitadelAuthorizeStep>?,
        val hooks: List<ZitadelLoginHook>?,
        val mfaAcrValues: List<String>?,
    )

    /**
     * The address to send the browser to, and the attempt that the address starts. The attempt
     * holds the verifier of the login, so the result prints only its class name.
     */
    class Prepared(
        val location: URI,
        val attempt: ZitadelLoginAttempt,
    ) {
        /** The class name only, so that the verifier of the attempt never reaches a log. */
        override fun toString(): String = "ZitadelLogin.Prepared"
    }

    /**
     * The result of an accepted answer: the token set that the server issued, and the session that
     * is opened from it. The tokens are secrets, so the result prints only its class name.
     */
    class Accepted(
        val set: ZitadelTokenSet,
        val session: ZitadelUserSession,
    ) {
        /** The class name only, so that the tokens never reach a log. */
        override fun toString(): String = "ZitadelLogin.Accepted"
    }

    /** A redirect to the server, and the cookies that keep the attempts of the login. */
    data class Started(
        val location: String,
        val cookies: List<String>,
    )

    private class Web(
        val sessions: ZitadelSessions,
        val attempts: ZitadelAttemptCookie,
    )

    private companion object {
        private val RESERVED: List<String> =
            listOf(
                "state",
                "nonce",
                "code_challenge",
                "code_challenge_method",
                "client_id",
                "redirect_uri",
                "response_type",
                "scope",
                "request",
            )
        private val DROPPED_CLAIMS: Set<String> = setOf("nonce", "at_hash", "c_hash", "exp", "iat")
    }
}
