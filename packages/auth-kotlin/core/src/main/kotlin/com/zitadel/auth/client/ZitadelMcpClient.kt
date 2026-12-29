package com.zitadel.auth.client

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.auth.ZitadelParts
import com.zitadel.auth.authorize.ZitadelAuthorizeAnswer
import com.zitadel.auth.authorize.ZitadelAuthorizeRequest
import com.zitadel.auth.authorize.ZitadelIssuerStep
import com.zitadel.auth.authorize.ZitadelPkceStep
import com.zitadel.auth.authorize.ZitadelStateStep
import com.zitadel.auth.credential.ZitadelRefreshToken
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelChallenge
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.grant.ZitadelCodeGrant
import com.zitadel.auth.grant.ZitadelRefreshGrant
import com.zitadel.auth.grant.ZitadelServiceGrant
import com.zitadel.auth.grant.ZitadelTokenClient
import com.zitadel.auth.grant.ZitadelTokenSet
import com.zitadel.auth.identifier.ZitadelIssuer
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Params
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.internal.Warnings
import com.zitadel.auth.metadata.ZitadelServerMetadata
import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.port.ZitadelServices
import java.io.IOException
import java.io.InputStream
import java.net.URI
import java.time.Duration
import java.time.Instant
import java.util.Locale

/**
 * Connects to protected MCP servers that are not known in advance. The server is named by its
 * address, and the library finds its login server through its protected-resource metadata, RFC
 * 9728, and its authorization server metadata. A login is started with PKCE and the scopes that the
 * server asks for, and the tokens are kept sealed in the store under a key of the owner and the
 * server. Every address that a remote document named is checked before a connection is made, so
 * that a token never reaches a private network, a plain address or another origin than the server
 * it is for. A login is recorded as an attempt, and the redirect address completes it with
 * [finish].
 */
class ZitadelMcpClient(
    private val auth: ZitadelAuth,
    private val options: Options = Options(),
) {
    private val redirectUrl: String
    private val store: ZitadelTokenStore
    private val registrations: List<ZitadelRegistration>
    private val sealer: ZitadelSealer
    private val services: ZitadelServices

    init {
        val redirect =
            options.redirectUrl
                ?: auth.config().redirectUrl
                ?: throw ZitadelAuthException.config("redirectUrl")
        val url = Urls.parse(redirect)
        if (
            url == null ||
                url.rawFragment != null ||
                (url.scheme != "https" && !Urls.isLoopback(url.host))
        ) {
            throw ZitadelAuthException.config("redirectUrl")
        }
        val given = options.registrations
        if (given != null && given.isEmpty()) {
            throw ZitadelAuthException.config("registrations")
        }
        val configuredStore = options.store
        if (configuredStore == null) {
            Warnings.warn(ZitadelAuthException.config("store"))
        }
        val secrets = auth.config().secrets
        if (
            configuredStore != null &&
                configuredStore !is ZitadelMemoryTokenStore &&
                secrets == null
        ) {
            throw ZitadelAuthException.config("secrets")
        }
        redirectUrl = redirect
        store = configuredStore ?: ZitadelMemoryTokenStore(auth.services().clock)
        if (given != null) {
            registrations = given
        } else {
            val clientId =
                auth.config().clientId ?: throw ZitadelAuthException.config("registrations")
            val credential = ZitadelParts.create(auth.config(), auth.options()).credential
            registrations =
                listOf(ZitadelFixedRegistration(auth.config().issuer, clientId, credential))
        }
        sealer =
            ZitadelSealer(
                secrets
                    ?: listOf(ZitadelSecret.of(Bytes.base64Url(auth.services().random.bytes(32)))),
            )
        services = auth.services().copy(http = guarded())
    }

    /**
     * The options of the MCP client. Every option has a default, and a setter returns the options
     * so that the calls can be chained. The defaults are: the client ID of the application at its
     * own issuer for the servers in [appClientServers] only, the memory of the process as the
     * store, no extra scopes, every scope that the server names except the reserved ones, every
     * https issuer with a public address, and two new logins after `insufficient_scope`.
     */
    class Options {
        internal var registrations: List<ZitadelRegistration>? = null
            private set

        internal var store: ZitadelTokenStore? = null
            private set

        internal var redirectUrl: String? = null
            private set

        internal var scopes: List<ZitadelScope> = emptyList()
            private set

        internal var serverScopes: List<ZitadelScope>? = null
            private set

        internal var allowedIssuers: List<ZitadelIssuer>? = null
            private set

        internal var maxStepUps: Int = 2
            private set

        internal var appClientServers: Set<String> = emptySet()
            private set

        /**
         * The registrations, tried in the order given. An empty list is refused when the client
         * starts.
         */
        fun registrations(vararg value: ZitadelRegistration): Options {
            registrations = value.toList()
            return this
        }

        /** The store that keeps the sealed values. Without it the memory of the process is used. */
        fun store(value: ZitadelTokenStore): Options {
            store = value
            return this
        }

        /**
         * The redirect address of every login. It must be https, or http on the own machine, and it
         * has no fragment. Default: the redirect address of the configuration.
         */
        fun redirectUrl(value: String): Options {
            redirectUrl = value
            return this
        }

        /** Extra scopes of every login. */
        fun scopes(value: List<ZitadelScope>): Options {
            scopes = value
            return this
        }

        /**
         * The only scopes accepted from a server, also a reserved one. An empty list accepts none.
         * Default: every scope but the reserved ones.
         */
        fun serverScopes(value: List<ZitadelScope>): Options {
            serverScopes = value
            return this
        }

        /**
         * The only issuers that a server may name. Default: every https issuer with a public
         * address.
         */
        fun allowedIssuers(value: List<ZitadelIssuer>): Options {
            allowedIssuers = value
            return this
        }

        /**
         * The origins of the MCP servers, such as `https://mcp.example.com`, that get the client ID
         * and credential of the application. `http` is accepted on the own machine only, and an
         * address with a path, a query, a fragment, user information or a wildcard is refused with
         * a configuration error for the field `appClientServers`. Default: none. It does not apply
         * to the registrations.
         */
        fun appClientServers(vararg value: String): Options {
            appClientServers = value.map { serverOrigin(it) }.toSet()
            return this
        }

        /** The number of new logins after `insufficient_scope`. Default: two. */
        fun maxStepUps(value: Int): Options {
            maxStepUps = value
            return this
        }
    }

    /**
     * A transport that carries the token of the owner. Before it is made, the server must be an
     * address that the library accepts, and a login is required when the owner has no token for the
     * server.
     *
     * @throws ZitadelAuthException `login_required` with the login address if the owner has to log
     *   in first
     */
    fun connect(server: ZitadelResourceUrl, owner: String): ZitadelHttp {
        if (owner.isEmpty()) {
            throw ZitadelAuthException.config("owner")
        }
        address(server.value)
        if (grant(server.value, owner) == null) {
            login(server.value, owner, probe(server.value), null, null)
        }
        return carrying { http, request, timeout, reader ->
            call(http, server, owner, request, timeout, reader)
        }
    }

    /**
     * A transport with a token without a user, from the client credentials grant. The token is
     * renewed once when the server rejects it as invalid, and a request whose address is not under
     * the server is refused.
     *
     * @throws ZitadelAuthException `config_invalid` for an address that is not valid, or
     *   `permission_missing`
     */
    fun connectService(server: ZitadelResourceUrl): ZitadelHttp {
        val checkedAddress = address(server.value)
        resource(server.value, probe(server.value))
        val lock = Any()
        var held: String? = null
        var until = 0L
        val token: (String?) -> String = { rejected ->
            synchronized(lock) {
                val soon = services.clock.now().epochSecond + 30
                val current = held
                if (current != null && current != rejected && until > soon) {
                    current
                } else {
                    val found = resource(server.value, null)
                    val scopes =
                        fromServer(found.scopes).map { ZitadelScope.of(it) }.toMutableList()
                    scopes.addAll(options.scopes)
                    val set =
                        tokenClient(found.issuer, server.value)
                            .tokens
                            .request(
                                ZitadelServiceGrant(scopes, listOf(server)),
                            )
                    val fresh = set.accessToken.reveal()
                    held = fresh
                    until = set.expiresAt?.epochSecond ?: 0L
                    fresh
                }
            }
        }
        return carrying { http, request, timeout, reader ->
            covered(checkedAddress, request.url)
            val first = token(null)
            val response = bearer(http, request, first, timeout, reader)
            val error = challenge(response)?.error
            when {
                response.status == 401 && error == "invalid_token" ->
                    bearer(http, request, token(first), timeout, reader)
                error == "insufficient_scope" || error == "insufficient_user_authentication" ->
                    throw ZitadelAuthException(ZitadelErrorCode.PERMISSION_MISSING)
                else -> response
            }
        }
    }

    /**
     * Completes a login from the request at the redirect address. The state of the request must
     * name an attempt of this owner that has not been completed, and the issuer and the client must
     * match the attempt. The tokens are then kept under the owner and the server of the attempt.
     *
     * @throws ZitadelAuthException `callback_invalid`, `issuer_mismatch` or `login_refused`
     */
    fun finish(request: ZitadelHttpRequest, owner: String): ZitadelResourceUrl {
        val params = Params.parse(request.url.rawQuery)
        val state = params.get("state")
        val attempt = if (state.isNullOrEmpty()) null else open(store.take(key("attempt", state)))
        val verifier = attempt?.verifier
        // The owner check stops a login that an attacker started for a victim.
        if (attempt == null || verifier == null || attempt.owner != owner) {
            throw ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID)
        }
        val metadata = discover(attempt.issuer).metadata
        val answer =
            ZitadelAuthorizeAnswer(
                params,
                state,
                null,
                verifier,
                attempt.issuer,
                metadata.authorizationResponseIssParameterSupported,
            )
        ZitadelStateStep(services.random).accept(answer)
        ZitadelIssuerStep().accept(answer)
        val code = params.get("code")
        if (params.get("error") != null) {
            throw ZitadelAuthException(ZitadelErrorCode.LOGIN_REFUSED)
        }
        if (code.isNullOrEmpty()) {
            throw ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID)
        }
        val server = ZitadelResourceUrl.of(attempt.server)
        val client = tokenClient(attempt.issuer, attempt.server)
        // A code goes only to the client that asked for it.
        if (client.clientId != attempt.clientId) {
            throw ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID)
        }
        val set =
            client.tokens.request(ZitadelCodeGrant(code, verifier, redirectUrl, listOf(server)))
        // A renewal that runs now must not replace the new login.
        locked(attempt.server, owner) {
            save(attempt.with(attempt.scopes, null, attempt.stepUps), set)
        }
        return server
    }

    private fun guarded(): ZitadelHttp {
        val checked: ZitadelHttp = CheckedHttp()
        return object : ZitadelHttp {
            override fun send(request: ZitadelHttpRequest, timeout: Duration): ZitadelHttpResponse {
                val route = route(request, checked)
                return route.http.send(route.request, timeout)
            }

            override fun stream(
                request: ZitadelHttpRequest,
                timeout: Duration,
                reader: (ZitadelHttpResponse, InputStream) -> Unit,
            ): ZitadelHttpResponse {
                val route = route(request, checked)
                return route.http.stream(route.request, timeout, reader)
            }
        }
    }

    private fun route(request: ZitadelHttpRequest, checked: ZitadelHttp): Route {
        val url = request.url
        val host = url.host ?: ""
        if (allowedPrivate(host)) {
            return Route(auth.services().http, request)
        }
        val bare = host.replace(Regex("^\\[|]\$"), "").lowercase(Locale.ROOT)
        val literal = bare.matches(Regex("[\\d.]+")) || bare.contains(":")
        if (
            !"https".equals(url.scheme, ignoreCase = true) ||
                bare.isEmpty() ||
                bare == "localhost" ||
                (literal && PrivateAddresses.isPrivate(bare))
        ) {
            throw ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED)
        }
        if (auth.options().http == null) {
            return Route(checked, request)
        }
        // A transport of the application connects on its own, so it gets the checked address.
        val address = CheckedHttp.publicAddress(bare).hostAddress
        return Route(auth.services().http, request.withPinnedAddress(address))
    }

    private fun allowedPrivate(host: String): Boolean {
        val allowed = auth.options().allowedPrivateHosts ?: return false
        return allowed.contains(host)
    }

    private fun carrying(exchange: Exchange): ZitadelHttp =
        object : ZitadelHttp {
            override fun send(request: ZitadelHttpRequest, timeout: Duration): ZitadelHttpResponse =
                exchange.run(services.http, request, timeout, null)

            override fun stream(
                request: ZitadelHttpRequest,
                timeout: Duration,
                reader: (ZitadelHttpResponse, InputStream) -> Unit,
            ): ZitadelHttpResponse = exchange.run(services.http, request, timeout, reader)
        }

    private fun bearer(
        http: ZitadelHttp,
        request: ZitadelHttpRequest,
        token: String,
        timeout: Duration,
        reader: ((ZitadelHttpResponse, InputStream) -> Unit)?,
    ): ZitadelHttpResponse {
        val sent = request.withHeader("authorization", "Bearer $token")
        return if (reader == null) http.send(sent, timeout) else http.stream(sent, timeout, reader)
    }

    private fun address(server: String): URI {
        val address = Urls.parse(server)
        if (
            address == null ||
                address.rawFragment != null ||
                (address.scheme != "https" && !allowedPrivate(address.host ?: ""))
        ) {
            throw ZitadelAuthException.config("server")
        }
        return address
    }

    private fun login(
        server: String,
        owner: String,
        challenge: ZitadelChallenge?,
        earlier: List<String>?,
        stepUps: Long?,
    ): Nothing {
        val resource = resource(server, challenge)
        val found = discover(resource.issuer)
        val endpoint =
            found.metadata.authorizationEndpoint
                ?: throw ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED)
        val clientId = client(found, server).clientId.value
        val asked = challenge?.scope ?: resource.scopes
        val scopes = LinkedHashSet<String>()
        // Stored scopes are filtered too: an older grant can hold any.
        scopes.addAll(fromServer(earlier ?: emptyList()))
        scopes.addAll(fromServer(asked))
        options.scopes.forEach { scopes.add(it.value) }
        if (found.scopesSupported.contains("offline_access")) {
            scopes.add("offline_access")
        }
        var request =
            ZitadelStateStep(services.random)
                .prepare(ZitadelAuthorizeRequest(Params(), null, null, null))
        request = ZitadelPkceStep(services.random).prepare(request)
        val state = request.state ?: throw ZitadelAuthException.config("state")
        store.putOwned(
            owner,
            key("attempt", state),
            seal(
                Stored(
                    owner,
                    server,
                    resource.issuer,
                    clientId,
                    scopes.toList(),
                    request.verifier,
                    null,
                    null,
                    null,
                    stepUps,
                ),
            ),
            ATTEMPT_SECONDS,
        )
        val values = LinkedHashMap<String, String?>()
        values["state"] = state
        values["code_challenge"] = request.params.get("code_challenge")
        values["code_challenge_method"] = "S256"
        values["response_type"] = "code"
        values["client_id"] = clientId
        values["redirect_uri"] = redirectUrl
        values["resource"] = server
        if (scopes.isNotEmpty()) {
            values["scope"] = scopes.joinToString(" ")
        }
        val acr = challenge?.acrValues
        if (acr != null && acr.isNotEmpty()) {
            values["acr_values"] = acr.joinToString(" ")
        }
        val maxAge = challenge?.maxAgeSeconds
        if (maxAge != null) {
            values["max_age"] = maxAge.toString()
        }
        val mark = endpoint.indexOf('?')
        val query = Params.parse(if (mark < 0) "" else endpoint.substring(mark + 1))
        for ((name, value) in values) {
            if (value != null) {
                query.set(name, value)
            }
        }
        val base = if (mark < 0) endpoint else endpoint.substring(0, mark)
        throw ZitadelAuthException.loginRequired(URI.create("$base?$query"), null)
    }

    private fun call(
        http: ZitadelHttp,
        server: ZitadelResourceUrl,
        owner: String,
        request: ZitadelHttpRequest,
        timeout: Duration,
        reader: ((ZitadelHttpResponse, InputStream) -> Unit)?,
    ): ZitadelHttpResponse {
        covered(named(server.value), request.url)
        var current: Stored =
            grant(server.value, owner) ?: login(server.value, owner, null, null, null)
        val expires = current.expires
        if (expires != null && expires <= services.clock.now().epochSecond + 30) {
            current = renew(server, owner, current)
        }
        val response = bearer(http, request, current.token(), timeout, reader)
        val challenge = challenge(response)
        val error = challenge?.error
        if (response.status == 401 && error == "invalid_token") {
            return bearer(http, request, renew(server, owner, current).token(), timeout, reader)
        }
        if (response.status == 403 && error == "insufficient_scope") {
            val stepUps = (current.stepUps ?: 0L) + 1
            if (stepUps > options.maxStepUps) {
                throw ZitadelAuthException(ZitadelErrorCode.PERMISSION_MISSING)
            }
            // Counted also when the user never finishes the new login.
            count(server.value, owner, stepUps)
            login(server.value, owner, challenge, current.scopes, stepUps)
        } else if (response.status == 401 && error == "insufficient_user_authentication") {
            login(server.value, owner, challenge, current.scopes, current.stepUps)
        } else if (response.ok() && current.stepUps != null) {
            count(server.value, owner, null)
        }
        return response
    }

    /** The challenge of a request without a token, or null. */
    private fun probe(server: String): ZitadelChallenge? =
        try {
            challenge(services.http.send(ZitadelHttpRequest.get(server), services.timeout))
        } catch (cause: IOException) {
            throw ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, cause)
        }

    /** The login server and the scopes of the protected resource, RFC 9728. */
    private fun resource(server: String, challenge: ZitadelChallenge?): Resource {
        val uri = named(server)
        val origin = Urls.origin(uri)
        val path = Urls.path(uri)
        val known = "$origin/.well-known/oauth-protected-resource"
        val metadataUrl = challenge?.resourceMetadata
        val lookups: List<Pair<String, String>> =
            if (challenge != null && metadataUrl != null) {
                listOf(Pair(metadataUrl, server))
            } else {
                listOf(Pair(known + (if (path == "/") "" else path), server), Pair(known, origin))
            }
        for (lookup in lookups) {
            named(lookup.first)
            val document = json(lookup.first) ?: continue
            val resource = document["resource"] as? String
            // A server can write the default port, which names the same address.
            if (
                resource == null ||
                    withoutDefaultPort(resource) != withoutDefaultPort(lookup.second)
            ) {
                break
            }
            val allowed = options.allowedIssuers
            val issuer =
                Json.texts(document["authorization_servers"]).firstOrNull { one ->
                    allowed == null || allowed.any { it.value == one }
                } ?: throw ZitadelAuthException(ZitadelErrorCode.ISSUER_NOT_ALLOWED)
            return Resource(issuer, Json.texts(document["scopes_supported"]))
        }
        throw ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED)
    }

    private fun discover(issuer: String): Discovered {
        val uri = named(issuer)
        val origin = Urls.origin(uri)
        val path = Urls.path(uri).replace(Regex("/\$"), "")
        val urls =
            mutableListOf(
                "$origin/.well-known/oauth-authorization-server$path",
                "$origin/.well-known/openid-configuration$path",
            )
        if (path.isNotEmpty()) {
            urls.add("$origin$path/.well-known/openid-configuration")
        }
        for (url in urls) {
            val document = json(url)
            if (document != null) {
                if (!Json.texts(document["code_challenge_methods_supported"]).contains("S256")) {
                    break
                }
                return Discovered(
                    ZitadelServerMetadata.parse(document, issuer),
                    Json.texts(document["scopes_supported"]),
                )
            }
        }
        throw ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED)
    }

    private fun json(url: String): Map<String, Any?>? {
        val response =
            try {
                services.http.send(
                    ZitadelHttpRequest.get(url).withHeader("accept", "application/json"),
                    services.timeout,
                )
            } catch (cause: IOException) {
                throw ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, cause)
            }
        if (!response.ok()) {
            return null
        }
        if (response.body.size > ZitadelHttp.MAX_ANSWER) {
            throw ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED)
        }
        return try {
            Json.`object`(response.text())
        } catch (ignored: IllegalArgumentException) {
            null
        }
    }

    private fun client(found: Discovered, server: String): ZitadelRegisteredClient {
        // The own client is only for a server that the developer listed.
        val applies =
            options.registrations != null ||
                options.appClientServers.contains(
                    Urls.origin(URI.create(server)).lowercase(Locale.ROOT),
                )
        val pool = if (applies) registrations else emptyList()
        for (registration in pool) {
            val client = registration.client(found.metadata)
            if (client != null) {
                return client
            }
        }
        throw ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED)
    }

    private fun tokenClient(issuer: String, server: String): Client {
        val found = discover(issuer)
        val client = client(found, server)
        return Client(
            client.clientId.value,
            ZitadelTokenClient({ found.metadata }, client.credential, services, client.clientId),
        )
    }

    /** One change at a time of the stored token of an owner and server. */
    private fun <T> locked(server: String, owner: String, work: () -> T): T {
        val seconds = maxOf(1L, (services.timeout.toMillis() + 999) / 1000) * 2
        return services.locker.withLock(
            key("token", owner, canonical(server)),
            seconds,
            seconds,
            work,
        )
    }

    /** Changes the count of new logins, and nothing else of the stored token. */
    private fun count(server: String, owner: String, stepUps: Long?) {
        locked(server, owner) {
            val current = grant(server, owner)
            if (current != null) {
                put(current.with(current.scopes, current.verifier, stepUps))
            }
            Unit
        }
    }

    /**
     * One renewal at a time for each owner and server. When the server refuses the refresh token,
     * the owner has to log in again, and the login is started.
     */
    private fun renew(server: ZitadelResourceUrl, owner: String, old: Stored): Stored {
        val renewed: Stored? =
            locked(server.value, owner) {
                val current = grant(server.value, owner)
                val refresh = current?.refresh
                if (current == null || current.access != old.access) {
                    current
                } else if (refresh == null) {
                    null
                } else {
                    try {
                        val client = tokenClient(current.issuer, server.value)
                        // A refresh token goes only to the client that got it.
                        if (client.clientId != current.clientId) {
                            null
                        } else {
                            save(
                                current,
                                client.tokens.request(
                                    ZitadelRefreshGrant(
                                        ZitadelRefreshToken.of(refresh),
                                        emptyList(),
                                        listOf(server),
                                    ),
                                ),
                            )
                        }
                    } catch (failure: ZitadelAuthException) {
                        if (
                            failure.code() == ZitadelErrorCode.SERVER_REFUSED &&
                                failure.serverError() != null
                        ) {
                            null
                        } else {
                            throw failure
                        }
                    }
                }
            }
        return renewed ?: login(server.value, owner, null, old.scopes, null)
    }

    private fun seal(value: Stored): String = sealer.seal("mcp-client", Json.write(value.wire()))

    private fun open(sealed: String?): Stored? {
        val plain = sealer.open("mcp-client", sealed) ?: return null
        return Stored.of(Json.`object`(plain))
    }

    private fun grant(server: String, owner: String): Stored? {
        val found = open(store.get(key("token", owner, canonical(server)))) ?: return null
        return if (found.access == null) null else found
    }

    private fun put(grant: Stored) {
        store.putOwned(
            grant.owner,
            key("token", grant.owner, canonical(grant.server)),
            seal(grant),
            RECORD_SECONDS,
        )
    }

    private fun save(record: Stored, tokens: ZitadelTokenSet): Stored {
        val expires: Instant = tokens.expiresAt ?: services.clock.now().plusSeconds(3600)
        val grant =
            Stored(
                record.owner,
                record.server,
                record.issuer,
                record.clientId,
                record.scopes,
                record.verifier,
                tokens.accessToken.reveal(),
                tokens.refreshToken?.reveal() ?: record.refresh,
                expires.epochSecond,
                record.stepUps,
            )
        put(grant)
        return grant
    }

    /** The scopes that a remote server named, without the ones that it must not get. */
    private fun fromServer(scopes: List<String>): List<String> {
        val accepted = options.serverScopes?.map { it.value }
        return scopes
            .flatMap { it.split(Regex("\\s+")) }
            .filter { scope ->
                scope.isNotEmpty() &&
                    (accepted?.contains(scope)
                        ?: RESERVED.none { start ->
                            scope.lowercase(Locale.ROOT).startsWith(start)
                        })
            }
    }

    /** The client ID and credential of a registration, as the token client needs them. */
    private class Client(val clientId: String, val tokens: ZitadelTokenClient)

    /** The metadata of a login server, with the scopes that it supports. */
    private class Discovered(val metadata: ZitadelServerMetadata, val scopesSupported: List<String>)

    /** The login server and the scopes of a protected resource. */
    private class Resource(val issuer: String, val scopes: List<String>)

    /** The transport and the request that a call sends through it. */
    private class Route(val http: ZitadelHttp, val request: ZitadelHttpRequest)

    /**
     * One call with the token. A null reader reads the answer in full, and a reader gets the body
     * as it comes, which is the way a stream is carried.
     */
    private fun interface Exchange {
        fun run(
            http: ZitadelHttp,
            request: ZitadelHttpRequest,
            timeout: Duration,
            reader: ((ZitadelHttpResponse, InputStream) -> Unit)?,
        ): ZitadelHttpResponse
    }

    /**
     * What is stored for one owner and server, and for one login attempt. All libraries share this
     * form. It holds the access token, the refresh token and the verifier, so its text form is
     * redacted.
     */
    private class Stored(
        val owner: String,
        val server: String,
        val issuer: String,
        val clientId: String,
        val scopes: List<String>,
        val verifier: String?,
        val access: String?,
        val refresh: String?,
        val expires: Long?,
        val stepUps: Long?,
    ) {
        /** The access token, which the grant of the owner always has. */
        fun token(): String = access ?: throw ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID)

        /** The form of the record with the wire names of the shared format. */
        fun wire(): Map<String, Any> =
            Json.of(
                "owner",
                owner,
                "server",
                server,
                "issuer",
                issuer,
                "clientId",
                clientId,
                "scopes",
                scopes,
                "verifier",
                verifier,
                "access",
                access,
                "refresh",
                refresh,
                "expires",
                expires,
                "stepUps",
                stepUps,
            )

        /** A copy with the scopes, the verifier and the count of new logins replaced. */
        fun with(nextScopes: List<String>, nextVerifier: String?, nextStepUps: Long?): Stored =
            Stored(
                owner,
                server,
                issuer,
                clientId,
                nextScopes,
                nextVerifier,
                access,
                refresh,
                expires,
                nextStepUps,
            )

        /** The redacted form, which never shows a token or a verifier. */
        override fun toString(): String = "[redacted]"

        companion object {
            /**
             * The record of the wire form, or null when a field that every record has is missing. A
             * record that was sealed by this library always has them.
             */
            fun of(wire: Map<String, Any?>): Stored? {
                val owner = Json.text(wire["owner"]) ?: return null
                val server = Json.text(wire["server"]) ?: return null
                val issuer = Json.text(wire["issuer"]) ?: return null
                val clientId = Json.text(wire["clientId"]) ?: return null
                return Stored(
                    owner,
                    server,
                    issuer,
                    clientId,
                    Json.texts(wire["scopes"]),
                    Json.text(wire["verifier"]),
                    Json.text(wire["access"]),
                    Json.text(wire["refresh"]),
                    (wire["expires"] as? Number)?.toLong(),
                    (wire["stepUps"] as? Number)?.toLong(),
                )
            }
        }
    }

    private companion object {
        private const val ATTEMPT_SECONDS = 600L
        private const val RECORD_SECONDS = 30L * 86_400L

        // The scopes with a meaning of ZITADEL: the urn scopes of v4, the team and provider scopes
        // of v5.
        private val RESERVED = listOf("urn:zitadel:", "team:", "idp:")

        /** The origin of an entry of the app client servers, which names nothing but a server. */
        private fun serverOrigin(entry: String): String {
            val url = Urls.parse(entry)
            val local = url != null && Urls.isLoopback(url.host)
            if (
                url == null ||
                    url.host == null ||
                    !("https".equals(url.scheme, ignoreCase = true) ||
                        ("http".equals(url.scheme, ignoreCase = true) && local)) ||
                    !(url.rawPath.isNullOrEmpty() || url.rawPath == "/") ||
                    url.rawUserInfo != null ||
                    entry.matches(Regex("(?s).*[?#*].*"))
            ) {
                throw ZitadelAuthException.config("appClientServers")
            }
            return Urls.origin(url).lowercase(Locale.ROOT)
        }

        private fun named(url: String): URI =
            Urls.parse(url) ?: throw ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED)

        private fun challenge(response: ZitadelHttpResponse): ZitadelChallenge? {
            val header = response.header("www-authenticate") ?: return null
            return ZitadelChallenge.parse(header)
        }

        /** The token goes only to the server that it is for, and only under its address. */
        private fun covered(base: URI, url: URI) {
            val target = Urls.parse(url.toString())
            val path = if (target == null) "" else Urls.path(target.normalize())
            val under = Urls.path(base)
            if (
                target == null ||
                    Urls.origin(target) != Urls.origin(base) ||
                    path != Urls.path(target) ||
                    path.matches(Regex("(?i).*(%2f|%5c|%2e).*")) ||
                    !(path == under || path.startsWith(under.replace(Regex("/\$"), "") + "/"))
            ) {
                throw ZitadelAuthException.config("url")
            }
        }

        private fun withoutDefaultPort(address: String): String =
            address
                .replace(Regex("^(https://[^/?#]*?):443(?=\$|[/?#])"), "\$1")
                .replace(Regex("^(http://[^/?#]*?):80(?=\$|[/?#])"), "\$1")

        /** The form of a server address in the keys of the store. */
        private fun canonical(server: String): String {
            val url = named(server)
            return Urls.origin(url) +
                Urls.path(url).replace(Regex("/\$"), "") +
                (if (url.rawQuery == null) "" else "?" + url.rawQuery)
        }

        private fun key(vararg parts: String): String =
            "zitadel:mcp:" +
                Bytes.sha256(Bytes.utf8(parts.joinToString("\u0000"))).joinToString("") {
                    "%02x".format(it)
                }
    }
}
