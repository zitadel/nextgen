package com.zitadel.auth.auth

import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.dialect.ZitadelDialect
import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.dialect.ZitadelTokenVerifier
import com.zitadel.auth.dialect.ZitadelV4Dialect
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.grant.ZitadelTokenClient
import com.zitadel.auth.grant.ZitadelTokenRenewer
import com.zitadel.auth.guard.ZitadelGuard
import com.zitadel.auth.guard.ZitadelGuardParts
import com.zitadel.auth.guard.ZitadelGuards
import com.zitadel.auth.guard.ZitadelLoginGuard
import com.zitadel.auth.guard.ZitadelRedirect
import com.zitadel.auth.guard.requiredPart
import com.zitadel.auth.identifier.ZitadelClientId
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelTeamId
import com.zitadel.auth.internal.KeyHandover
import com.zitadel.auth.internal.Params
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.jose.ZitadelJwt
import com.zitadel.auth.jose.ZitadelKeySet
import com.zitadel.auth.jose.ZitadelPublicKey
import com.zitadel.auth.login.ZitadelAttemptCookie
import com.zitadel.auth.login.ZitadelLogin
import com.zitadel.auth.login.ZitadelLoginStartOptions
import com.zitadel.auth.logout.ZitadelLogout
import com.zitadel.auth.logout.ZitadelLogoutReceiver
import com.zitadel.auth.metadata.ZitadelDiscovery
import com.zitadel.auth.metadata.ZitadelServerMetadata
import com.zitadel.auth.middleware.ZitadelRouteHandler
import com.zitadel.auth.middleware.ZitadelSessionMiddleware
import com.zitadel.auth.permission.ZitadelAction
import com.zitadel.auth.permission.ZitadelAnswer
import com.zitadel.auth.permission.ZitadelDecider
import com.zitadel.auth.permission.ZitadelObjectRef
import com.zitadel.auth.permission.ZitadelPermissions
import com.zitadel.auth.permission.ZitadelQuestion
import com.zitadel.auth.permission.ZitadelRoleDecider
import com.zitadel.auth.permission.ZitadelScopeDecider
import com.zitadel.auth.permission.ZitadelSubject
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelServices
import com.zitadel.auth.proof.ZitadelDPoPSender
import com.zitadel.auth.proof.ZitadelProofSender
import com.zitadel.auth.proxy.ZitadelHostedProxy
import com.zitadel.auth.resource.ZitadelLocalVerifier
import com.zitadel.auth.resource.ZitadelProtectedResource
import com.zitadel.auth.resource.ZitadelRemoteVerifier
import com.zitadel.auth.resource.ZitadelTokenFormVerifier
import com.zitadel.auth.session.ZitadelCookieSession
import com.zitadel.auth.session.ZitadelHostedSession
import com.zitadel.auth.session.ZitadelMe
import com.zitadel.auth.session.ZitadelSessions
import com.zitadel.auth.session.ZitadelStoredSession
import com.zitadel.auth.session.ZitadelUserSession
import com.zitadel.auth.session.ZitadelUserSessionSource
import com.zitadel.auth.token.ZitadelTokenSource
import com.zitadel.auth.token.ZitadelTokens
import java.net.URI
import kotlin.coroutines.cancellation.CancellationException

/**
 * The whole library for one application. Building it checks the settings and the options, and makes
 * no call to the server; the metadata and the keys are read on the first use, or by [ready]. The
 * instance gives the sessions, the login and logout routes, the guards, the token client, the token
 * verifier and the protected resources, and it refuses a feature that its settings do not enable.
 */
class ZitadelAuth(
    settings: ZitadelAuthConfig,
    given: ZitadelAuthOptions = ZitadelAuthOptions.none(),
) {
    private val config: ZitadelAuthConfig = settings.check()
    private val options: ZitadelAuthOptions = given
    private var keySet: ZitadelKeySet? = null
    private var keySetUrl: String? = null

    init {
        checkMetadata(options.serverMetadata)
        ZitadelRouteHandler.checkReceivers(options.logoutReceivers ?: emptyMap())
    }

    private val parts: ZitadelParts = ZitadelParts.create(config, options)
    private val services: ZitadelServices = parts.services
    private val dialect: ZitadelDialect = parts.dialect
    private val discovery: ZitadelDiscovery = ZitadelDiscovery(services)
    private val proof: ZitadelProofSender? = proofSender()
    private val tokenClientId: ZitadelClientId? =
        config.clientId ?: config.projectId?.let { ZitadelClientId.of(it.value) }
    private val tokenClient: ZitadelTokenClient =
        ZitadelTokenClient({ metadata() }, parts.credential, services, tokenClientId).let { client
            ->
            if (proof is ZitadelDPoPSender) client.withDpop(proof) else client
        }
    private val sealer: ZitadelSealer? = config.secrets?.let { ZitadelSealer(it) }
    private val renewer: ZitadelTokenRenewer? = sealer?.let {
        ZitadelTokenRenewer(tokenClient, it, services)
    }
    private val tokens: ZitadelTokens =
        ZitadelTokens(
            ZitadelTokens.Settings(
                client = tokenClient,
                services = services,
                clientId = config.clientId?.value ?: "",
                sealer = sealer,
                renewer = renewer,
                replacesAccessToken = dialect is ZitadelV4Dialect,
                issuer = config.issuer.value,
                proof = proof,
                loginUrl = resourceLoginUrlOrNull(),
                projectScopes = { projects -> dialect.scopes(null, null, projects) },
            ),
        )
    private val jwt: ZitadelJwt = ZitadelJwt(options.algorithms, services.clock, config.leeway())
    private val tokenVerifier: ZitadelTokenVerifier =
        options.tokenVerifier
            ?: ZitadelTokenFormVerifier(
                ZitadelLocalVerifier({ keys() }, dialect, jwt, services.telemetry),
                ZitadelRemoteVerifier(tokenClient, 0L, dialect),
            )
    private val permissions: ZitadelPermissions =
        ZitadelPermissions(
            listOfNotNull<ZitadelDecider>(
                options.decider,
                ZitadelRoleDecider(),
                ZitadelScopeDecider(),
            ),
        )
    private val hosted: ZitadelHostedSession? = hostedSource()
    private val wiring: Wiring =
        when {
            hosted != null -> hostedWiring(hosted, jwt)
            sealer != null -> webWiring(sealer, renewer, jwt)
            else -> Wiring(null, null, null, null)
        }
    private val loginStart: ZitadelGuardParts.Login? =
        wiring.login?.let { login ->
            ZitadelGuardParts.Login { request, returnTo, assurance ->
                val found =
                    login.start(
                        request,
                        ZitadelLoginStartOptions.builder()
                            .returnTo(returnTo)
                            .assurance(assurance)
                            .build(),
                    )
                ZitadelRedirect(found.location, found.cookies)
            }
        }
    private val guards: ZitadelGuards =
        ZitadelGuards(
            ZitadelGuardParts(
                sessions = wiring.sessions,
                dialect = dialect,
                login = loginStart,
                verifier = tokenVerifier,
                permissions = permissions,
                clock = services.clock,
                leewaySeconds = config.leeway(),
                mfaAcrValues = mfaValues(),
                loginPath = if (hosted != null) config.loginPath else null,
                signIn = if (hosted != null) config.signIn else null,
                telemetry = services.telemetry,
            ),
        )

    /** The class name only, so that the secrets of the settings never reach a log. */
    override fun toString(): String = "ZitadelAuth"

    /** The settings of the application, checked and with every default filled in. */
    fun config(): ZitadelAuthConfig = config

    /**
     * The options that the application gave, as they were given. They are kept so that the MCP
     * client can read the private hosts it may call.
     */
    fun options(): ZitadelAuthOptions = options

    /**
     * The services that every call uses: the HTTP client, the clock, the random source, the cache,
     * the locker and the telemetry.
     */
    fun services(): ZitadelServices = services

    /** The dialect of the server, which is Nextgen (v5) unless the options replace it. */
    fun dialect(): ZitadelDialect = dialect

    /** The client that calls the token, introspection and revocation endpoints. */
    fun tokenClient(): ZitadelTokenClient = tokenClient

    /**
     * The tokens of the application: the service tokens, the access tokens of the sessions and the
     * revocations.
     */
    fun tokens(): ZitadelTokens = tokens

    /** The verifier of the access tokens, which the options may replace. */
    fun tokenVerifier(): ZitadelTokenVerifier = tokenVerifier

    /** The permissions that answer the roles, the scopes and the actions of the application. */
    fun permissions(): ZitadelPermissions = permissions

    /**
     * The guards of the application, which check each request against the sessions and the
     * permissions.
     */
    fun guards(): ZitadelGuards = guards

    /**
     * The server metadata: the metadata given in the options, or the discovery document of the
     * issuer. The discovery document is read on each call that needs it, and a document that is not
     * valid is refused by the discovery.
     */
    fun metadata(): ZitadelServerMetadata =
        options.serverMetadata ?: discovery.discover(config.issuer.value)

    /**
     * Reads the metadata and the keys now, so that a server that cannot be reached or that serves a
     * bad document fails at start and not at the first request. It does nothing for the hosted
     * mode, which has no keys of its own.
     */
    fun ready() {
        if (!config.hosted()) {
            metadata()
            keys()(null)
        }
    }

    /**
     * The sessions of the web mode, or of the hosted mode. Without web settings it is refused with
     * a configuration error for `redirectUrl`.
     */
    fun sessions(): ZitadelSessions = requiredPart(wiring.sessions, "redirectUrl")

    /**
     * The logout of the web mode, or of the hosted mode. Without web settings it is refused for
     * `redirectUrl`.
     */
    fun logout(): ZitadelLogout = requiredPart(wiring.logout, "redirectUrl")

    /**
     * The login of the web mode. Without web settings it is a login that only starts with the
     * configuration of the library, and it refuses to start for `redirectUrl`.
     */
    fun login(): ZitadelLogin =
        wiring.login
            ?: ZitadelLogin(
                loginParts(
                    null,
                    null,
                    ZitadelJwt(options.algorithms, services.clock, config.leeway()),
                ),
            )

    /**
     * The reads of the signed-in user of the hosted mode, or null when the request has no session
     * or the application is not hosted. A null session gives null.
     */
    fun me(session: ZitadelUserSession?): ZitadelMe? = wiring.sessions?.hosted()?.me(session)

    /** The guard of the pages that the options name, or the login guard when they name none. */
    fun defaultGuard(): ZitadelGuard = options.defaultGuard ?: guards.login()

    /**
     * The source of the service tokens of the application, which is asked for a token on each call.
     */
    fun serviceTokenSource(): () -> ZitadelTokenSource = { tokens.service() }

    /**
     * The login and logout routes and the hosted proxy. The back-channel logout receiver is added
     * when the session source keeps an index, unless the options name their own receivers.
     */
    fun routes(): ZitadelRouteHandler {
        val web = sessions()
        val receivers: Map<String, ZitadelLogoutReceiver?> =
            options.logoutReceivers
                ?: if ((wiring.source as? ZitadelStoredSession)?.index() != null) {
                    mapOf("backchannel-logout" to logout().backChannel())
                } else {
                    emptyMap()
                }
        val hostedSession = web.hosted()
        val proxy = hostedSession?.let {
            ZitadelHostedProxy(
                it,
                config.issuer.value,
                config.redirectUrl,
                config.loginPath,
                options.clientAddress,
            )
        }
        val host: ((ZitadelHttpRequest) -> String?)? = hostedSession?.let { session ->
            { request: ZitadelHttpRequest -> Urls.host(session.origin(request)) }
        }
        return ZitadelRouteHandler(
            ZitadelRouteHandler.Parts(
                redirectUrl = config.redirectUrl,
                host = host,
                login = wiring.login,
                logout = logout(),
                receivers = receivers,
                proxy = proxy,
            ),
        )
    }

    /**
     * The session middleware of the web mode and of the hosted mode, which opens the session of
     * each request.
     */
    fun middleware(): ZitadelSessionMiddleware = ZitadelSessionMiddleware(sessions(), dialect)

    /**
     * A protected resource at the address, with the default options: a user as the only kind of
     * caller.
     */
    fun resource(address: ZitadelResourceUrl): ZitadelProtectedResource =
        resource(address, ZitadelProtectedResource.Options.none())

    /**
     * A protected resource at the address, with the given options. Its guard checks the caller of
     * each request against the token verifier and the permissions of this instance.
     */
    fun resource(
        address: ZitadelResourceUrl,
        values: ZitadelProtectedResource.Options,
    ): ZitadelProtectedResource =
        ZitadelProtectedResource(address, config.issuer, tokenVerifier, values, permissions)

    /**
     * Whether the caller has a role or a scope, or may do an action. [decide] gives the whole
     * answer. Without an object and a team the question is asked for the whole application.
     */
    fun can(
        principal: ZitadelPrincipal,
        subject: ZitadelSubject,
        `object`: ZitadelObjectRef? = null,
        team: ZitadelTeamId? = null,
    ): Boolean = decide(principal, subject, `object`, team).allowed

    /**
     * Asks one question about a role, a scope or an action, and gives the answer with its reason. A
     * subject that no decider answers is refused with a configuration error for `decider`.
     */
    fun decide(
        principal: ZitadelPrincipal,
        subject: ZitadelSubject,
        `object`: ZitadelObjectRef? = null,
        team: ZitadelTeamId? = null,
    ): ZitadelAnswer =
        permissions.decide(listOf(ZitadelQuestion(principal, subject, `object`, team))).first()

    /**
     * Whether the answer is yes for every object. For no object the answer is true, so that an
     * empty list allows. [decideAll] gives each answer.
     */
    fun canAll(
        principal: ZitadelPrincipal,
        subject: ZitadelSubject,
        objects: List<ZitadelObjectRef>,
    ): Boolean = decideAll(principal, subject, objects).all { it.allowed }

    /** Asks the same question for many objects. The answers keep the order of the objects. */
    fun decideAll(
        principal: ZitadelPrincipal,
        subject: ZitadelSubject,
        objects: List<ZitadelObjectRef>,
    ): List<ZitadelAnswer> =
        permissions.decide(objects.map { ZitadelQuestion(principal, subject, it, null) })

    /** Whether a decider of the application answers the kind of the action. */
    fun canAnswer(action: ZitadelAction): Boolean = permissions.canAnswer(action.kind())

    private fun mfaValues(): List<String> = options.mfaAcrValues ?: listOf("mfa")

    private fun proofSender(): ZitadelProofSender? {
        val signer = options.dpop ?: return options.proofSender
        if (options.proofSender != null) {
            throw ZitadelAuthException.config("proofSender")
        }
        return ZitadelDPoPSender(signer, services.clock)
    }

    /**
     * The keys of the server. Signing keys given in the options are returned for every key ID. Else
     * the keys are read from the address of the metadata. Without metadata, the keys that the set
     * already holds stay in use, unless the metadata was refused. A metadata document without a
     * keys address is refused by the server refusal error.
     */
    private fun keys(): (String?) -> List<ZitadelPublicKey> {
        val given = options.signingKeys
        if (given != null) {
            return { _ -> given }
        }
        val url: String? =
            try {
                metadata().keysUrl
            } catch (e: RuntimeException) {
                if (e is CancellationException) {
                    throw e
                }
                val current = currentKeys()
                if (
                    current == null ||
                        (e is ZitadelAuthException &&
                            e.code() != ZitadelErrorCode.SERVER_UNAVAILABLE)
                ) {
                    throw e
                }
                return { kid -> current.keys(kid) }
            }
        if (url == null) {
            throw ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED)
        }
        val set = keysAt(url)
        return { kid -> set.keys(kid) }
    }

    @Synchronized private fun currentKeys(): ZitadelKeySet? = keySet

    @Synchronized
    private fun keysAt(url: String): ZitadelKeySet {
        val held = keySet
        if (held != null && url == keySetUrl) {
            return held
        }
        val made = ZitadelKeySet(url, services)
        if (held != null) {
            KeyHandover.takeOver(held, made)
        }
        keySet = made
        keySetUrl = url
        return made
    }

    private fun resourceLoginUrlOrNull(): ((ZitadelResourceUrl) -> URI)? {
        val redirect = config.redirectUrl
        if (redirect == null || config.hosted()) {
            return null
        }
        return { resource -> resourceLoginUrl(redirect, resource) }
    }

    private fun resourceLoginUrl(redirect: String, resource: ZitadelResourceUrl): URI {
        val params = Params()
        params.add("resource", resource.value)
        return URI.create(URI.create(redirect).resolve("login").toString() + "?" + params)
    }

    private fun hostedSource(): ZitadelHostedSession? {
        val found: ZitadelUserSessionSource? =
            options.sessionSource
                ?: if (config.hosted()) {
                    ZitadelHostedSession(
                        config.projectId,
                        config.projectSecret,
                        services.http,
                        services.clock,
                    )
                } else {
                    null
                }
        val hostedFound = found as? ZitadelHostedSession ?: return null
        return hostedFound.forServer(
            config.issuer.value,
            config.redirectUrl?.startsWith("http:") == true,
            config.redirectUrl == null,
            config.trustForwardedHeaders,
            requiredPart(config.proxyTimeout, "proxyTimeout"),
        )
    }

    private fun hostedWiring(hostedSession: ZitadelHostedSession, jwt: ZitadelJwt): Wiring {
        val sessions =
            ZitadelSessions(
                hostedSession,
                null,
                services.clock,
                { team, origin -> hostedLoginUrl(team, origin) },
                services.locker,
                services.timeout.seconds,
            )
        val logout =
            ZitadelLogout(
                ZitadelLogout.Parts(
                    config,
                    services,
                    { metadata() },
                    { keys() },
                    jwt,
                    sessions,
                    null,
                    tokenClient,
                    null,
                    null,
                ),
            )
        return Wiring(hostedSession, sessions, null, logout)
    }

    private fun webWiring(
        sealerOf: ZitadelSealer,
        renewerOf: ZitadelTokenRenewer?,
        jwt: ZitadelJwt,
    ): Wiring {
        val redirect = requiredPart(config.redirectUrl, "redirectUrl")
        val secure = redirect.startsWith("https:")
        val source: ZitadelUserSessionSource =
            options.sessionSource
                ?: ZitadelCookieSession(
                    sealerOf,
                    requiredPart(config.lifetime, "lifetime"),
                    services.clock,
                    secure,
                )
        val sessions =
            ZitadelSessions(
                source,
                renewerOf,
                services.clock,
                { team, _ -> webLoginUrl(redirect, team) },
                services.locker,
                services.timeout.seconds,
            )
        val login =
            ZitadelLogin(
                loginParts(sessions, ZitadelAttemptCookie(sealerOf, services.clock, secure), jwt),
            )
        val index = (source as? ZitadelStoredSession)?.index()
        val logout =
            ZitadelLogout(
                ZitadelLogout.Parts(
                    config,
                    services,
                    { metadata() },
                    { keys() },
                    jwt,
                    sessions,
                    sealerOf,
                    tokenClient,
                    index,
                    null,
                ),
            )
        return Wiring(source, sessions, login, logout)
    }

    private fun hostedLoginUrl(team: ZitadelTeamId?, origin: String?): URI? {
        val signIn = requiredPart(config.signIn, "signIn").withTeam(team?.value)
        val page =
            ZitadelLoginGuard.loginPageUrl(
                requiredPart(config.loginPath, "loginPath"),
                URI.create("http://app.invalid/"),
                signIn,
            )
        val base = config.redirectUrl ?: origin?.let { "$it/" } ?: return null
        return URI.create(base).resolve(page)
    }

    private fun webLoginUrl(redirect: String, team: ZitadelTeamId?): URI {
        val base = URI.create(redirect).resolve("login").toString()
        return URI.create(if (team == null) base else base + "?team=" + Params.encode(team.value))
    }

    private fun loginParts(
        sessions: ZitadelSessions?,
        attempts: ZitadelAttemptCookie?,
        jwt: ZitadelJwt?,
    ): ZitadelLogin.Parts =
        ZitadelLogin.Parts(
            config,
            services,
            dialect,
            tokenClient,
            sessions,
            attempts,
            { metadata() },
            { keys() },
            jwt,
            options.authorizeSteps,
            options.loginHooks,
            mfaValues(),
        )

    private fun checkMetadata(metadata: ZitadelServerMetadata?) {
        if (metadata == null) {
            return
        }
        if (
            config.issuer.value != metadata.issuer ||
                !Urls.isSecure(metadata.tokenEndpoint) ||
                (metadata.keysUrl == null && options.signingKeys == null)
        ) {
            throw ZitadelAuthException.config("serverMetadata")
        }
    }

    /**
     * The parts of the sessions and the logout of one mode, which are null when the mode has none.
     */
    private class Wiring(
        val source: ZitadelUserSessionSource?,
        val sessions: ZitadelSessions?,
        val login: ZitadelLogin?,
        val logout: ZitadelLogout?,
    )
}
