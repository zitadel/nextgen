package com.zitadel.auth.policy

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.authorize.ZitadelAssurance
import com.zitadel.auth.authzen.ZitadelAuthZenDecider
import com.zitadel.auth.authzen.ZitadelCelSubset
import com.zitadel.auth.authzen.ZitadelCoazEvaluator
import com.zitadel.auth.authzen.ZitadelEvaluation
import com.zitadel.auth.authzen.ZitadelExpressionEvaluator
import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.dialect.ZitadelExpectation
import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.dialect.ZitadelPrincipalKind
import com.zitadel.auth.dialect.ZitadelTokenVerifier
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelChallenge
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.guard.ZitadelRefuse
import com.zitadel.auth.identifier.ZitadelAudience
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelRole
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.internal.Warnings
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.proof.ZitadelProofChecker
import com.zitadel.auth.resource.ZitadelBinding
import com.zitadel.auth.resource.ZitadelResourceDocument
import com.zitadel.auth.resource.ZitadelSentToken
import com.zitadel.auth.telemetry.ZitadelAttributes
import java.io.ByteArrayOutputStream
import java.net.URI
import java.nio.charset.StandardCharsets
import java.util.HexFormat
import java.util.Locale
import java.util.UUID
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicLong
import java.util.function.Supplier

/**
 * Protects an MCP server over HTTP. It verifies the token, applies the rules of each tool, prompt
 * and resource, and filters the lists. Requests and answers are buffered. A request is refused
 * unless a rule allows it, and a rule that cannot be read is a configuration error that refuses the
 * request.
 */
class ZitadelMcpEndpoint(
    private val auth: ZitadelAuth,
    private val handler: Handler,
    private val options: Options,
) {
    /**
     * The MCP server behind the endpoint. [ZitadelHttpRequest] is the request that the server
     * receives, and the principal is null for an anonymous caller.
     */
    fun interface Handler {
        /**
         * Answers one request of the server for the caller, or for nobody when the principal is
         * null.
         */
        fun handle(request: ZitadelHttpRequest, principal: ZitadelPrincipal?): ZitadelHttpResponse
    }

    /**
     * An answer, and for a `GET` that opens one the event stream to put between server and client.
     */
    data class Opened(val response: ZitadelHttpResponse, val events: ZitadelMcpEndpoint.Events?)

    /**
     * The event stream of a `GET`. Everything the server writes into it goes through [filter]. A
     * stream that was opened without a token ends when its session gets an owner.
     */
    inner class Events
    internal constructor(
        private val listFilter: ListFilter,
        private val principal: ZitadelPrincipal?,
        private val key: String?,
    ) : AutoCloseable {
        private val event = ByteArrayOutputStream()
        private val endLock = Any()
        private var lineStart = 0
        private var returned = false
        @Volatile private var finished = false
        private var ending: (() -> Unit)? = null

        /** What to send for what the server wrote: the events that are complete, filtered. */
        @Synchronized
        fun filter(bytes: ByteArray): ByteArray {
            val out = ByteArrayOutputStream()
            for (one in bytes) {
                if (finished) {
                    break
                }
                val c = one.toInt()
                val second = returned && c == '\n'.code
                returned = c == '\r'.code
                if (second) {
                    continue
                }
                if (c != '\r'.code && c != '\n'.code) {
                    event.write(c)
                } else if (event.size() > lineStart) {
                    event.write('\n'.code)
                    lineStart = event.size()
                } else if (event.size() > 0) {
                    out.writeBytes(filtered())
                }
            }
            return out.toByteArray()
        }

        /** What is left when the server ends the stream. */
        @Synchronized
        fun rest(): ByteArray = if (finished || event.size() == 0) ByteArray(0) else filtered()

        private fun filtered(): ByteArray {
            val text = ListFilter.withoutMark(event.toString(StandardCharsets.UTF_8))
            event.reset()
            lineStart = 0
            return Bytes.utf8(
                listFilter.event(text.removeSuffix("\n"), null, principal, null) + "\n\n",
            )
        }

        /** True once nothing more may be sent. */
        fun ended(): Boolean = finished

        /**
         * [action] closes the stream of the server. It runs at once if the stream has ended
         * already.
         */
        fun onEnd(action: () -> Unit) {
            synchronized(endLock) {
                ending = action
                if (!finished) {
                    return
                }
            }
            action()
        }

        internal fun end() {
            val action =
                synchronized(endLock) {
                    finished = true
                    ending
                }
            close()
            action?.invoke()
        }

        /**
         * Call it when the stream is closed. It leaves the stream out of the streams of its
         * session.
         */
        override fun close() {
            val name = key ?: return
            streams.computeIfPresent(name) { _, open ->
                open.remove(this)
                if (open.isEmpty()) null else open
            }
        }
    }

    /** The state of a URL question: answered, or the result to give back to the client. */
    data class Asked(val answered: Boolean, val result: Map<String, Any?>?)

    /**
     * The options of an endpoint. Every setter returns the options, so that they can be chained.
     */
    class Options internal constructor(internal val resourceUrl: ZitadelResourceUrl) {
        internal var metadataUrl: String? = null
        internal var verifier: ZitadelTokenVerifier? = null
        internal var audiences: List<ZitadelAudience>? = null
        internal var scopes: List<ZitadelScope>? = null
        internal var callers: List<ZitadelPrincipalKind>? = null
        internal var bodyLimit: Int? = null
        internal var hosts: List<String>? = null
        internal var origins: List<String>? = null
        internal var consentOrigins: List<String> = emptyList()
        internal var anonymousListing: Boolean? = null
        internal var visibleToEveryone: Boolean = false
        internal var rulesPerRequest: Boolean = false
        internal var mfaAcrValues: List<String>? = null
        internal var proofs: List<ZitadelProofChecker>? = null
        internal var decider: ZitadelCoazEvaluator? = null
        internal var authzen: String? = null
        internal var expressionEvaluator: ZitadelExpressionEvaluator? = null
        internal val resourceTemplates: MutableList<(String) -> (String) -> Boolean> =
            mutableListOf()

        /**
         * Sets the address of the protected resource metadata, which must have the origin of the
         * resource.
         */
        fun metadataUrl(v: String): Options {
            metadataUrl = v
            return this
        }

        /**
         * Sets the verifier of the tokens. Without one, the verifier of the auth facade checks
         * them.
         */
        fun verifier(v: ZitadelTokenVerifier): Options {
            verifier = v
            return this
        }

        /** Sets the audiences that a token may carry. */
        fun audiences(v: List<ZitadelAudience>): Options {
            audiences = v
            return this
        }

        /** Sets the scopes that every call needs. */
        fun scopes(v: List<ZitadelScope>): Options {
            scopes = v
            return this
        }

        /** Sets the kinds of caller that may call the server. */
        fun callers(vararg v: ZitadelPrincipalKind): Options {
            callers = v.toList()
            return this
        }

        /** Sets the largest request body in bytes, which is between 64 KiB and 16 MiB. */
        fun bodyLimit(v: Int): Options {
            bodyLimit = v
            return this
        }

        /** Sets the hosts that a request may name. */
        fun hosts(vararg v: String): Options {
            hosts = v.toList()
            return this
        }

        /** Sets the other origins that a browser may call the server from. */
        fun origins(vararg v: String): Options {
            origins = v.toList()
            return this
        }

        /** Other https origins that a consent link may point to, besides the login server's. */
        fun consentOrigins(vararg v: String): Options {
            consentOrigins = v.toList()
            return this
        }

        /** Sets whether an anonymous caller may list the entries that are public. */
        fun anonymousListing(v: Boolean): Options {
            anonymousListing = v
            return this
        }

        /** Sets whether the entries without a rule of their own are shown to everyone. */
        fun visibleToEveryone(v: Boolean): Options {
            visibleToEveryone = v
            return this
        }

        /** Sets whether the rules are read again for every request, instead of once. */
        fun rulesPerRequest(v: Boolean): Options {
            rulesPerRequest = v
            return this
        }

        /** Sets the authentication context values that count as a second factor. */
        fun mfaAcrValues(v: List<String>): Options {
            mfaAcrValues = v
            return this
        }

        /** Sets the proof checkers, such as the DPoP checker. */
        fun proofs(vararg v: ZitadelProofChecker): Options {
            proofs = v.toList()
            return this
        }

        /** Sets the decision point of the COAZ mappings. */
        fun decider(v: ZitadelCoazEvaluator): Options {
            decider = v
            return this
        }

        /** Sets the endpoint of an AuthZEN decision point, which is used instead of a decider. */
        fun authzen(v: String): Options {
            authzen = v
            return this
        }

        /** Sets the reader of the mapping expressions. Without one, the CEL subset reads them. */
        fun expressionEvaluator(v: ZitadelExpressionEvaluator): Options {
            expressionEvaluator = v
            return this
        }

        /**
         * Adds the matcher the server routes a resource template with. An address that it, or the
         * built-in matcher, takes is under the rules of the template.
         */
        fun resourceTemplates(v: (String) -> (String) -> Boolean): Options {
            resourceTemplates.add(v)
            return this
        }
    }

    /**
     * An anonymous session that is open, with the time it was last seen and its order of arrival.
     */
    private class Anonymous(val session: String, val order: Long, seen: Long) {
        @Volatile var seen: Long = seen
    }

    private val anonymous = ConcurrentHashMap<String, Anonymous>()
    private val anonymousOrder = AtomicLong()
    private val sessionRules = LinkedHashMap<String?, ListFilter.Rules>()
    private val streams = ConcurrentHashMap<String, MutableSet<Events>>()
    @Volatile private var cachedRules: ListFilter.Rules? = null
    private val span = ThreadLocal<MutableMap<String, Any>>()
    private var relisted: Long = Long.MIN_VALUE / 2

    private val resource: URI
    private val metadataUrl: String
    private val bodyLimit: Int
    private val hosts: Set<String>
    private val origins: Set<String>
    private val callers: List<ZitadelPrincipalKind>
    private val proofs: List<ZitadelProofChecker>
    private val decider: ZitadelCoazEvaluator?
    private val questions: UrlQuestions

    init {
        val url = Urls.parse(options.resourceUrl.value)
        val local = url != null && Urls.isLoopback(url.host)
        if (url == null || (url.scheme != "https" && !local)) {
            throw ZitadelAuthException.config("resourceUrl")
        }
        val metadata =
            options.metadataUrl
                ?: ZitadelResourceDocument(options.resourceUrl, emptyList(), null, null).url()
        val parsedMetadata = Urls.parse(metadata)
        if (
            parsedMetadata == null ||
                parsedMetadata.host == null ||
                Urls.origin(parsedMetadata) != Urls.origin(url)
        ) {
            throw ZitadelAuthException.config("metadataUrl")
        }
        val limit = options.bodyLimit ?: (1 shl 20)
        if (limit < 64 shl 10 || limit > 16 shl 20) {
            throw ZitadelAuthException.config("bodyLimit")
        }
        val givenCallers = options.callers
        if (givenCallers != null && givenCallers.isEmpty()) {
            throw ZitadelAuthException.config("callers")
        }
        proofs = options.proofs ?: emptyList()
        val dpop = ZitadelBinding.dpop(proofs)
        if (dpop != null && !dpop.allowBearer() && options.anonymousListing != false) {
            throw ZitadelAuthException.config("anonymousListing")
        }
        val allowed = LinkedHashSet<String>(listOf(Urls.origin(url)))
        for (one in options.origins ?: emptyList()) {
            val origin = Urls.parse(one)
            if (origin == null || origin.host == null) {
                throw ZitadelAuthException.config("origins")
            }
            allowed.add(Urls.origin(origin))
        }
        val consent = LinkedHashSet<String>()
        for (one in options.consentOrigins) {
            val canonical =
                UrlQuestions.settingOrigin(one)
                    ?: throw ZitadelAuthException.config("consentOrigins")
            consent.add(canonical)
        }
        val givenAudiences = options.audiences
        if (
            givenAudiences != null && givenAudiences.any { it.value != options.resourceUrl.value }
        ) {
            Warnings.warn(ZitadelAuthException.config("audiences"))
        }
        var coaz = options.decider
        val authzenEndpoint = options.authzen
        if (authzenEndpoint != null) {
            if (options.decider != null) {
                throw ZitadelAuthException.config("decider")
            }
            if (authzenEndpoint.isEmpty()) {
                throw ZitadelAuthException.config("authzen")
            }
            coaz =
                ZitadelAuthZenDecider(
                    ZitadelAuthZenDecider.Source(
                        auth.config().issuer.value,
                        auth.services().http,
                        auth.services().timeout,
                        Supplier { auth.serviceTokenSource()() },
                    ),
                    ZitadelAuthZenDecider.Options(authzenEndpoint, null, null, null, null),
                )
        }
        resource = url
        metadataUrl = metadata
        bodyLimit = limit
        origins = allowed
        this.decider = coaz
        val given =
            options.hosts
                ?: listOf(Urls.host(url) ?: throw ZitadelAuthException.config("resourceUrl"))
        hosts = given.map { hostOf(it) }.toSet()
        callers = givenCallers ?: listOf(ZitadelPrincipalKind.USER)
        questions = UrlQuestions(auth, options.resourceUrl.value, consent)
    }

    /** The server card of the server, served at the address that the card names. */
    fun serverCard(card: ZitadelServerCard): (ZitadelHttpRequest) -> ZitadelHttpResponse =
        card.serve(options.resourceUrl.value)

    /** The AI catalog that lists [cards], or the card of this server when [cards] is null. */
    fun aiCatalog(cards: List<URI>?): (ZitadelHttpRequest) -> ZitadelHttpResponse =
        ZitadelServerCard.catalog(
            cards
                ?: listOf(URI.create(options.resourceUrl.value.removeSuffix("/") + "/server-card")),
        )

    /** Sends the user to a page of this server. Call it from a tool. */
    fun askUrl(
        principal: ZitadelPrincipal?,
        tool: String,
        arguments: Map<String, Any?>,
        opensLinks: Boolean,
        question: ZitadelUrlQuestion,
    ): Asked = questions.ask(principal, tool, arguments, opensLinks, question)

    /**
     * Offers the consent link of a consent-required refusal. The library never fetches the link.
     */
    fun askConsent(
        principal: ZitadelPrincipal?,
        tool: String,
        arguments: Map<String, Any?>,
        opensLinks: Boolean,
        error: ZitadelAuthException,
    ): Asked = questions.askConsent(principal, tool, arguments, opensLinks, error)

    /** Call it on the page of a question. */
    fun urlAnswer(request: ZitadelHttpRequest): ZitadelUrlAnswer = questions.answer(request)

    /** The protected resource metadata. */
    fun metadata(): ZitadelHttpResponse =
        ZitadelResourceDocument(
                options.resourceUrl,
                listOf(auth.config().issuer.value),
                scopes().map { ZitadelScope.of(it) },
                proofs,
            )
            .toResponse()

    /**
     * The scopes of the options and of every rule. The metadata is served also when the server
     * cannot be listed, so a listing that fails leaves out the scopes of the rules.
     */
    private fun scopes(): List<String> {
        val scopes = LinkedHashSet<String>()
        options.scopes?.forEach { scopes.add(it.value) }
        val rules =
            try {
                load(null, null)
            } catch (e: RuntimeException) {
                null
            }
        rules?.let { r ->
            listOf(r.tools, r.prompts, r.resources).flatten().forEach { entry ->
                scopes.addAll(
                    Json.texts(Json.map(Json.map(entry.meta)[ZitadelPolicy.ACCESS_KEY])["scopes"]),
                )
            }
        }
        return ArrayList(scopes)
    }

    private fun withScopes(response: ZitadelHttpResponse): ZitadelHttpResponse {
        val challenge = response.header("www-authenticate")
        if (response.status != 401 || challenge == null || challenge.contains("scope=\"")) {
            return response
        }
        val scopes = scopes()
        if (scopes.isEmpty()) {
            return response
        }
        val headers = LinkedHashMap(response.headers)
        val scopeText = "scope=\"" + scopes.joinToString(" ") + "\", resource_metadata="
        headers.replaceAll { name, values ->
            if (!name.equals("www-authenticate", ignoreCase = true)) {
                values
            } else {
                values.map { v -> v.replace("resource_metadata=", scopeText) }
            }
        }
        return ZitadelHttpResponse(response.status, headers, response.body)
    }

    /** Answers one request of the MCP server. */
    fun handle(request: ZitadelHttpRequest): ZitadelHttpResponse {
        val opened = open(request)
        opened.events?.close()
        return opened.response
    }

    /** Like [handle], for a server that answers a `GET` with a stream that stays open. */
    fun open(request: ZitadelHttpRequest): Opened {
        val events = arrayOfNulls<Events>(1)
        val response = answer(request, events)
        return Opened(response, events[0])
    }

    private fun answer(request: ZitadelHttpRequest, events: Array<Events?>): ZitadelHttpResponse {
        val response = withScopes(observed(request, events))
        val origin = request.header("origin")
        if (
            origin == null ||
                !allowsOrigin(origin) ||
                Urls.path(request.url) == Urls.path(URI.create(metadataUrl))
        ) {
            return response
        }
        return response
            .withHeader("access-control-allow-origin", origin)
            .withHeader("access-control-expose-headers", EXPOSED)
            .addHeader("vary", "Origin")
    }

    private fun observed(request: ZitadelHttpRequest, events: Array<Events?>): ZitadelHttpResponse =
        auth.services().telemetry.observe(
            ZitadelAttributes.SPAN_MCP_CALL,
            LinkedHashMap<String, Any>(),
        ) { attributes ->
            span.set(attributes)
            try {
                val response = serve(request, events)
                if (response.status >= 400) {
                    val code =
                        if (response.status >= 500) {
                            ZitadelErrorCode.SERVER_UNAVAILABLE
                        } else {
                            ZitadelErrorCode.TOKEN_INVALID
                        }
                    attributes.putIfAbsent(ZitadelAttributes.ERROR_CODE, code.wire())
                }
                response
            } finally {
                span.remove()
            }
        }

    private fun allowsOrigin(header: String): Boolean {
        if (!ORIGIN_SHAPE.matches(header)) {
            return false
        }
        val origin = Urls.parse(header) ?: return false
        return origin.host != null && origins.contains(Urls.origin(origin))
    }

    private fun hostOf(host: String): String {
        val port = if (resource.scheme == "https") ":443" else ":80"
        val lower = host.lowercase(Locale.ROOT)
        return if (lower.endsWith(port)) lower.substring(0, lower.length - port.length) else lower
    }

    private fun serve(request: ZitadelHttpRequest, events: Array<Events?>): ZitadelHttpResponse {
        if (
            request.method == "GET" && Urls.path(request.url) == Urls.path(URI.create(metadataUrl))
        ) {
            return metadata()
        }
        val host =
            request.header("host") ?: Urls.host(request.url) ?: return ZitadelHttpResponse.of(421)
        if (!hosts.contains(hostOf(host))) {
            return ZitadelHttpResponse.of(421)
        }
        val origin = request.header("origin")
        if (origin != null && !allowsOrigin(origin)) {
            return ZitadelHttpResponse.of(403)
        }
        if (
            origin != null &&
                request.method == "OPTIONS" &&
                request.header("access-control-request-method") != null
        ) {
            return preflight(request)
        }
        var parsed: Any? = null
        if (request.method == "POST") {
            if (request.body.size > bodyLimit) {
                return ZitadelHttpResponse.of(413)
            }
            parsed =
                try {
                    Message.parseStrict(Bytes.strictUtf8(request.body))
                } catch (e: IllegalArgumentException) {
                    return ZitadelHttpResponse.of(400)
                }
        }
        val added = LinkedHashMap<String, String>()
        var response = admit(request, parsed, added, events)
        for ((name, value) in added) {
            response = response.addHeader(name, value)
        }
        return response
    }

    private fun preflight(request: ZitadelHttpRequest): ZitadelHttpResponse {
        val asked = request.header("access-control-request-headers")
        val headers = StringBuilder(ALLOWED)
        for (name in (asked ?: "").split(",")) {
            if (PARAMETER_HEADER.matches(name.strip())) {
                headers.append(", ").append(name.strip())
            }
        }
        return ZitadelHttpResponse.of(204)
            .withHeader("access-control-allow-methods", "GET, POST, DELETE")
            .withHeader("access-control-allow-headers", headers.toString())
            .withHeader("access-control-max-age", "600")
    }

    private fun admit(
        request: ZitadelHttpRequest,
        parsedIn: Any?,
        added: MutableMap<String, String>,
        events: Array<Events?>,
    ): ZitadelHttpResponse {
        var parsed = parsedIn
        val sent = ZitadelSentToken.read(request)
        val scheme = sent.scheme
        val token = sent.token
        if (sent.invalid) {
            return refuse(
                400,
                ZitadelErrorCode.TOKEN_INVALID,
                "invalid_request",
                null,
                scheme,
                false,
            )
        }
        var principal: ZitadelPrincipal? = null
        if (token != null) {
            val verified =
                try {
                    verify(token)
                } catch (e: ZitadelAuthException) {
                    return if (e.temporary()) {
                        unavailable(e.code())
                    } else {
                        refuse(401, e.code(), "invalid_token", null, scheme, false)
                    }
                }
            principal = verified
            val refused = checkProofs(request, scheme, verified, added)
            if (refused != null) {
                return refused
            }
        } else {
            val authorization = request.header("authorization")
            if (authorization != null && authorization.isNotEmpty()) {
                return refuse(401, ZitadelErrorCode.LOGIN_REQUIRED)
            }
        }
        val session = request.header("mcp-session-id")
        val version = request.header("mcp-protocol-version")
        var context: Map<String, String>? = null
        var forwarded = request
        val listingAnonymously = options.anonymousListing != false
        if (request.method == "POST") {
            if (parsed is List<*>) {
                return ZitadelHttpResponse.of(400)
            }
            var message: Map<String, Any?> = Coaz.objectOf(parsed)
            val params = Coaz.objectOf(message["params"])
            val methodName = message["method"]
            if (methodName is String) {
                span.get()?.put(ZitadelAttributes.MCP_METHOD, methodName)
            }
            if (
                Message.LISTINGS.containsKey(message["method"].toString()) &&
                    params.containsKey("cursor")
            ) {
                val rest = LinkedHashMap(params)
                rest.remove("cursor")
                val copy = LinkedHashMap(message)
                copy["params"] = rest
                message = copy
                parsed = copy
                forwarded = forwarded.withBody(Json.write(copy))
            }
            val stranger = if (session == null) null else checkSession(session, principal)
            if (session != null && stranger == null) {
                context = contextOf(session, version)
            }
            val targets = subscribed(message) ?: return ZitadelHttpResponse.of(400)
            val decisions = ArrayList<Decision>()
            for (target in targets) {
                val mappings = ArrayList<Any?>()
                val refused = check(target, principal, token, mappings, context, scheme)
                if (refused != null) {
                    return if (refused.status == 503 && stranger != null) stranger else refused
                }
                asServed(target).forEach { served -> decisions.add(Decision(served, mappings)) }
            }
            if (stranger != null) {
                return stranger
            }
            for (decision in decisions) {
                val refused =
                    if (principal == null) null
                    else decide(principal, decision.message, decision.mappings)
                if (refused != null) {
                    return refused
                }
            }
        } else if (
            principal == null && !(listingAnonymously && request.method in setOf("GET", "DELETE"))
        ) {
            return refuse(401, ZitadelErrorCode.LOGIN_REQUIRED)
        } else {
            val refusedCaller =
                if (principal == null) null else checkCaller(principal, scheme, false)
            if (refusedCaller != null) {
                return refusedCaller
            }
            val refusedSession = if (session == null) null else checkSession(session, principal)
            if (refusedSession != null) {
                return refusedSession
            }
            context = if (session == null) null else contextOf(session, version)
        }
        if (scheme == "dpop") {
            forwarded = forwarded.withHeader("authorization", "Bearer $token")
        }
        val answer = handler.handle(forwarded, principal)
        if (request.method == "DELETE" && session != null && answer.ok()) {
            anonymous.remove(sessionKey(session))
        }
        val made = answer.header("mcp-session-id")
        if (made != null && made != session) {
            val refused = bindSession(made, principal)
            if (refused != null) {
                return refused
            }
        }
        if (request.method == "GET" && answer.ok()) {
            events[0] = openStream(token, context, principal, session)
        }
        val message = Coaz.objectOf(parsed)
        val listing = Message.LISTINGS[message["method"].toString()]
        return filter(token, context).filtered(answer, listing, principal, message["id"])
    }

    private fun openStream(
        token: String?,
        context: Map<String, String>?,
        principal: ZitadelPrincipal?,
        session: String?,
    ): Events {
        val key = if (principal == null && session != null) sessionKey(session) else null
        val stream = Events(filter(token, context), principal, key)
        if (key != null) {
            streams.compute(key) { _, open ->
                val all = open ?: ConcurrentHashMap.newKeySet<Events>()
                all.add(stream)
                all
            }
            try {
                if ("anonymous" != auth.services().cache.get(key)) {
                    stream.end()
                }
            } catch (e: RuntimeException) {
                Warnings.warn(e)
                stream.end()
            }
        }
        return stream
    }

    private fun endStreams(key: String) {
        val open = streams[key] ?: return
        open.toList().forEach { it.end() }
    }

    private fun contextOf(session: String, version: String?): Map<String, String> {
        val out = LinkedHashMap<String, String>()
        out["mcp-session-id"] = session
        if (version != null) {
            out["mcp-protocol-version"] = version
        }
        return out
    }

    private fun filter(token: String?, context: Map<String, String>?): ListFilter =
        ListFilter(
            object : ListFilter.Source {
                override fun coaz(): ZitadelCoazEvaluator? = decider

                override fun visibleToEveryone(): Boolean = options.visibleToEveryone

                override fun changed() {
                    cachedRules = null
                    synchronized(sessionRules) {
                        sessionRules.clear()
                    }
                }

                override fun load(): ListFilter.Rules = this@ZitadelMcpEndpoint.load(token, context)

                override fun call(method: String, params: Map<String, Any?>): Map<String, Any?> =
                    this@ZitadelMcpEndpoint.call(method, params, token, context)

                override fun mayCall(
                    meta: Any?,
                    principal: ZitadelPrincipal?,
                    list: String,
                ): Boolean = this@ZitadelMcpEndpoint.mayCall(meta, principal, list)

                override fun questions(
                    principal: ZitadelPrincipal?,
                    message: Map<String, Any?>,
                    mappings: List<Any?>,
                ): List<ZitadelEvaluation>? = principal?.let { questionsOf(it, message, mappings) }
            },
        )

    private fun sessionKey(session: String): String =
        "zitadel:mcp:session:" + HexFormat.of().formatHex(Bytes.sha256(Bytes.utf8(session)))

    private fun ownerOf(principal: ZitadelPrincipal?): String {
        if (principal == null) {
            return "anonymous"
        }
        val claims = principal.claims
        val client = claims.text("client_id") ?: claims.text("azp")
        return Json.write(
            listOf(principal.kind.wire(), claims.text("iss"), client, principal.id.value),
        )
    }

    private fun checkSession(session: String, principal: ZitadelPrincipal?): ZitadelHttpResponse? {
        val mine = ownerOf(principal)
        return try {
            val key = sessionKey(session)
            val cache = auth.services().cache
            val owner = cache.get(key)
            if (principal != null && mine == owner) {
                anonymous.remove(key)
                return bindSession(session, principal)
            }
            if ("anonymous" != owner) {
                return ZitadelHttpResponse.of(404)
            }
            auth.services().locker.withLock<ZitadelHttpResponse?>(key, 10L, 5L) {
                val now = cache.get(key)
                if ("anonymous" != now && mine != now) {
                    return@withLock ZitadelHttpResponse.of(404)
                }
                if (principal == null || checkCaller(principal, "", false) == null) {
                    cache.put(key, mine, SESSION_SECONDS)
                    if (principal != null) {
                        anonymous.remove(key)
                        endStreams(key)
                    } else {
                        val known = anonymous[key]
                        if (known != null) {
                            known.seen = auth.services().clock.now().toEpochMilli()
                        }
                    }
                }
                null
            }
        } catch (e: RuntimeException) {
            Warnings.warn(e)
            unavailable(ZitadelErrorCode.SERVER_UNAVAILABLE)
        }
    }

    private fun bindSession(session: String, principal: ZitadelPrincipal?): ZitadelHttpResponse? =
        try {
            val key = sessionKey(session)
            auth.services().cache.put(key, ownerOf(principal), SESSION_SECONDS)
            if (principal == null) {
                val evicted = makeRoom(key)
                anonymous[key] =
                    Anonymous(
                        session,
                        anonymousOrder.incrementAndGet(),
                        auth.services().clock.now().toEpochMilli(),
                    )
                if (evicted != null) {
                    close(evicted.first, evicted.second.session)
                }
            }
            null
        } catch (e: RuntimeException) {
            Warnings.warn(e)
            unavailable(ZitadelErrorCode.SERVER_UNAVAILABLE)
        }

    @Synchronized
    private fun makeRoom(next: String): Pair<String, Anonymous>? {
        val idle = auth.services().clock.now().toEpochMilli() - IDLE_SECONDS * 1000
        anonymous.values.removeIf { it.seen < idle }
        if (anonymous.containsKey(next) || anonymous.size < MAX_ANONYMOUS) {
            return null
        }
        val oldest =
            anonymous.entries.minWithOrNull(
                compareBy<MutableMap.MutableEntry<String, Anonymous>> { it.value.seen }
                    .thenBy { it.value.order },
            ) ?: return null
        anonymous.remove(oldest.key)
        return Pair(oldest.key, oldest.value)
    }

    private fun close(key: String, session: String) {
        try {
            val cache = auth.services().cache
            val closed =
                auth.services().locker.withLock(key, 10L, 5L) {
                    if ("anonymous" != cache.get(key)) {
                        return@withLock false
                    }
                    cache.put(key, "closed", SESSION_SECONDS)
                    true
                }
            if (closed) {
                endStreams(key)
                handler.handle(
                    ZitadelHttpRequest.of("DELETE", options.resourceUrl.value)
                        .withHeader("mcp-session-id", session),
                    null,
                )
            }
        } catch (e: RuntimeException) {
            Warnings.warn(e)
        }
    }

    private fun questionsOf(
        principal: ZitadelPrincipal,
        message: Map<String, Any?>,
        mappings: List<Any?>,
    ): List<ZitadelEvaluation>? {
        val audiences = ArrayList<String>(listOf(options.resourceUrl.value))
        options.audiences?.forEach { audiences.add(it.value) }
        return Coaz.of(
            principal,
            message,
            mappings,
            audiences,
            options.expressionEvaluator ?: ZitadelCelSubset(),
        )
    }

    private fun mayCall(meta: Any?, principal: ZitadelPrincipal?, list: String): Boolean {
        val map = Json.map(meta)
        val mapped = map.containsKey(ZitadelPolicy.COAZ_KEY)
        if (mapped && decider == null) {
            Warnings.warn(ZitadelAuthException.config("decider"))
        }
        if (mapped && (decider == null || principal == null)) {
            return false
        }
        val access: ZitadelPolicy =
            try {
                if (map.containsKey(ZitadelPolicy.ACCESS_KEY)) {
                    ZitadelPolicy.parse(map[ZitadelPolicy.ACCESS_KEY])
                } else {
                    ZitadelPolicy.builder().build()
                }
            } catch (e: ZitadelAuthException) {
                return false
            }
        if (access.isPublic == true) {
            return true
        }
        if (principal == null || (access.team?.argument != null && list == "resources")) {
            return false
        }
        val team = access.team
        val needsTeam = team != null && (team.required == true || team.argument != null)
        return isCaller(access, principal) &&
            hasRole(access, principal) &&
            !(needsTeam && principal.team == null) &&
            !(principal.kind == ZitadelPrincipalKind.SERVICE &&
                checkLogin(access, principal, emptyList(), "") != null)
    }

    private fun isCaller(access: ZitadelPolicy, principal: ZitadelPrincipal): Boolean =
        callers.contains(principal.kind) &&
            (access.callers == null || access.callers.contains(principal.kind))

    private fun hasRole(access: ZitadelPolicy, principal: ZitadelPrincipal): Boolean {
        val roles = access.roles
        return roles == null ||
            roles.isEmpty() ||
            roles.all { principal.holds(ZitadelRole.of(it), principal.team) }
    }

    private fun verify(token: String): ZitadelPrincipal {
        val given = options.audiences
        val audiences: List<ZitadelAudience> =
            if (given == null || given.isEmpty()) {
                listOf(ZitadelAudience.of(options.resourceUrl.value))
            } else {
                given
            }
        val verifier = options.verifier ?: auth.tokenVerifier()
        return verifier.verify(
            ZitadelAccessToken.of(token),
            ZitadelExpectation(auth.config().issuer, audiences, null),
        )
    }

    private fun proofRetryLater(status: Int, code: ZitadelErrorCode): ZitadelHttpResponse {
        span.get()?.put(ZitadelAttributes.ERROR_CODE, code.wire())
        return retryLater(status, code)
    }

    private fun checkProofs(
        request: ZitadelHttpRequest,
        scheme: String,
        principal: ZitadelPrincipal,
        added: MutableMap<String, String>,
    ): ZitadelHttpResponse? {
        var seen = request
        if (ZitadelBinding.dpop(proofs) != null) {
            val query = request.url.rawQuery
            seen =
                request.withUrl(
                    URI.create(
                        Urls.origin(request.url) +
                            Urls.path(resource) +
                            (if (query == null) "" else "?$query"),
                    ),
                )
        }
        val result =
            ZitadelBinding.check(seen, options.resourceUrl.value, scheme, principal.claims, proofs)
        added.putAll(result.headers)
        val refused = result.refused ?: return null
        return if (refused.status != 401) {
            proofRetryLater(refused.status, refused.code)
        } else {
            refuse(401, refused.code, refused.name, null, scheme, false)
        }
    }

    private fun refuse(
        status: Int,
        code: ZitadelErrorCode,
        error: String? = null,
        scope: List<String>? = null,
        scheme: String = "",
        bound: Boolean = false,
    ): ZitadelHttpResponse =
        refuseChallenged(
            status,
            code,
            ZitadelChallenge.builder().error(error).scope(scope),
            error != null || scope != null,
            scheme,
            bound,
        )

    private fun refuseChallenged(
        status: Int,
        code: ZitadelErrorCode,
        fields: ZitadelChallenge.Builder,
        withValues: Boolean,
        scheme: String,
        bound: Boolean,
    ): ZitadelHttpResponse {
        span.get()?.put(ZitadelAttributes.ERROR_CODE, code.wire())
        var challenges: List<ZitadelChallenge> = emptyList()
        if (status == 401 || withValues) {
            val base = fields.resourceMetadata(metadataUrl).build()
            challenges = ZitadelBinding.challenges(base, if (bound) "dpop" else scheme, proofs)
            if (bound) {
                challenges = challenges.filter { it.scheme == "DPoP" }.take(1)
            }
        }
        return ZitadelRefuse.of(status, code, challenges, emptyMap(), status == 500, null)
            .toResponse()
    }

    private fun checkCaller(
        principal: ZitadelPrincipal,
        scheme: String,
        bound: Boolean,
    ): ZitadelHttpResponse? {
        if (!callers.contains(principal.kind)) {
            return refuse(403, ZitadelErrorCode.PERMISSION_MISSING)
        }
        val scopes: List<ZitadelScope> = options.scopes ?: emptyList()
        if (!scopes.all { principal.hasScope(it) }) {
            return refuse(
                403,
                ZitadelErrorCode.PERMISSION_MISSING,
                "insufficient_scope",
                scopes.map { it.value },
                scheme,
                bound,
            )
        }
        return null
    }

    private fun denied(principal: ZitadelPrincipal?): ZitadelHttpResponse =
        if (principal == null) {
            refuse(401, ZitadelErrorCode.LOGIN_REQUIRED)
        } else {
            refuse(403, ZitadelErrorCode.PERMISSION_MISSING)
        }

    private fun check(
        message: Map<String, Any?>,
        principal: ZitadelPrincipal?,
        token: String?,
        mappings: MutableList<Any?>,
        context: Map<String, String>?,
        scheme: String,
    ): ZitadelHttpResponse? {
        val method = message["method"] as? String
        val params = Coaz.objectOf(message["params"])
        val named = if (method == null) null else entryOf(method, params)
        val listingAnonymously = options.anonymousListing != false
        if (named == null) {
            val unknown =
                method != null && method !in Message.OPEN && !method.startsWith("notifications/")
            if (unknown && listOf("name", "uri", "ref").any { params[it] != null }) {
                return denied(principal)
            }
            if (principal != null) {
                return checkCaller(principal, scheme, false)
            }
            val open =
                method != null &&
                    listingAnonymously &&
                    (method in Message.OPEN || method.startsWith("notifications/"))
            val decided =
                decider != null &&
                    Coaz.needsDecision(method) &&
                    !Message.LISTINGS.containsKey(method.toString())
            return if (open && !decided) null else refuse(401, ZitadelErrorCode.LOGIN_REQUIRED)
        }
        val list = named[0]
        val name: Any? =
            if (named[1].startsWith("ref.")) {
                Coaz.objectOf(params["ref"])[named[1].substring(4)]
            } else {
                params[named[1]]
            }
        val entries = ArrayList<ZitadelPolicy>()
        val names = ArrayList<String>()
        val completion = method == "completion/complete"
        try {
            var rules = load(if (principal == null) null else token, context)
            val forms = ArrayList<String>()
            if (name is String) {
                forms.add(name)
            }
            var normal: String? = null
            if (list == "resources" && forms.isNotEmpty()) {
                normal = Urls.href(forms[0])
                if (normal != null) {
                    forms.add(normal)
                }
            }
            var matches = find(rules, list, forms)
            val now = auth.services().clock.now().toEpochMilli()
            if (matches.isEmpty() && !options.rulesPerRequest && now - relisted >= 1000) {
                relisted = now
                cachedRules = null
                rules = load(if (principal == null) null else token, context)
                matches = find(rules, list, forms)
            }
            val served = if (completion) null else normal
            val written =
                if (list == "resources" && !completion && forms.isNotEmpty()) forms[0] else null
            val single = rules.resources.mapNotNull { it.address }
            val disguised =
                written != null &&
                    !single.contains(written) &&
                    (!Address.readAsWritten(written) ||
                        single.any { o -> Address.bare(o) == Address.bare(written) })
            if (
                matches.isEmpty() ||
                    disguised ||
                    (served != null && matches.none { e -> e.match(served) })
            ) {
                return denied(principal)
            }
            for (entry in matches) {
                val meta = Json.map(entry.meta)
                val mapping = meta[ZitadelPolicy.COAZ_KEY]
                if (meta.containsKey(ZitadelPolicy.COAZ_KEY)) {
                    if (decider == null) {
                        throw ZitadelAuthException.config("decider")
                    }
                    Coaz.questions(mapping)
                    mappings.add(mapping)
                }
                val access: ZitadelPolicy =
                    if (meta.containsKey(ZitadelPolicy.ACCESS_KEY)) {
                        ZitadelPolicy.parse(meta[ZitadelPolicy.ACCESS_KEY])
                    } else {
                        ZitadelPolicy.builder().build()
                    }
                names.addAll(entry.names)
                val argument = access.team?.argument
                if (argument != null) {
                    names.add(argument)
                }
                if (mapping != null) {
                    names.addAll(mapped(mapping))
                }
                entries.add(access)
            }
        } catch (e: ZitadelAuthException) {
            Warnings.warn(e)
            return if (e.code() == ZitadelErrorCode.CONFIG_INVALID) {
                refuse(500, ZitadelErrorCode.CONFIG_INVALID)
            } else {
                unavailable(ZitadelErrorCode.SERVER_UNAVAILABLE)
            }
        } catch (e: RuntimeException) {
            Warnings.warn(e)
            return unavailable(ZitadelErrorCode.SERVER_UNAVAILABLE)
        }
        val dpop = ZitadelBinding.dpop(proofs)
        val bearer = dpop == null || dpop.allowBearer()
        val unprovable = entries.any { a ->
            (a.proof == ZitadelProof.DPOP && dpop == null) || (a.isPublic == true && !bearer)
        }
        if (principal == null && (mappings.isNotEmpty() || unprovable)) {
            val bound = entries.any { a -> a.proof == ZitadelProof.DPOP }
            return refuse(401, ZitadelErrorCode.LOGIN_REQUIRED, null, null, scheme, bound)
        }
        if (unprovable) {
            Warnings.warn(ZitadelAuthException.config("access"))
            return refuse(500, ZitadelErrorCode.CONFIG_INVALID)
        }
        val arguments = Coaz.objectOf(params["arguments"])
        if (principal != null) {
            for (access in entries) {
                val refused = apply(access, principal, arguments, list, scheme)
                if (refused != null) {
                    return refused
                }
            }
        }
        val takes = method == "tools/call" || method == "prompts/get"
        return if (takes && misspelled(params["arguments"], names)) ZitadelHttpResponse.of(400)
        else null
    }

    private fun find(
        rules: ListFilter.Rules,
        list: String,
        forms: List<String>,
    ): List<ListFilter.Entry> = rules.of(list).filter { e -> forms.any { e.match(it) } }

    private fun decide(
        principal: ZitadelPrincipal,
        message: Map<String, Any?>,
        mappings: List<Any?>,
    ): ZitadelHttpResponse? {
        val decider = decider ?: return null
        if (!Coaz.needsDecision(message["method"])) {
            return null
        }
        val id = message["id"]
        return try {
            val asked =
                questionsOf(principal, message, mappings) ?: return ListFilter.error(id, -32001)
            if (asked.any { it.resource.id.isEmpty() }) {
                return ListFilter.error(id, -32602)
            }
            val answers = decider.evaluate(asked)
            if (answers.size != asked.size) {
                return ListFilter.error(id, -32603)
            }
            if (answers.all { it.allowed }) null else ListFilter.error(id, -32001)
        } catch (e: ZitadelAuthException) {
            Warnings.warn(e)
            ListFilter.error(
                id,
                if (e.code() == ZitadelErrorCode.CONFIG_INVALID) -32602 else -32603,
            )
        } catch (e: RuntimeException) {
            Warnings.warn(e)
            ListFilter.error(id, -32603)
        }
    }

    private fun apply(
        access: ZitadelPolicy,
        principal: ZitadelPrincipal?,
        arguments: Map<String, Any?>,
        list: String,
        scheme: String,
    ): ZitadelHttpResponse? {
        if (access.isPublic == true) {
            return if (principal == null) null else checkCaller(principal, scheme, false)
        }
        val bound = access.proof == ZitadelProof.DPOP
        val all = LinkedHashSet<String>()
        options.scopes?.forEach { all.add(it.value) }
        access.scopes?.let { all.addAll(it) }
        val scopes: List<String> = all.toList()
        val scopeList: List<String>? = if (scopes.isEmpty()) null else scopes
        if (principal == null) {
            return refuse(401, ZitadelErrorCode.LOGIN_REQUIRED, null, scopeList, scheme, bound)
        }
        if (bound && scheme != "dpop") {
            return refuse(
                401,
                ZitadelErrorCode.PROOF_INVALID,
                "invalid_token",
                scopeList,
                scheme,
                true,
            )
        }
        if (!isCaller(access, principal) || !hasRole(access, principal)) {
            return refuse(403, ZitadelErrorCode.PERMISSION_MISSING)
        }
        val team = access.team
        val argument = team?.argument
        if (team != null && argument != null && list == "resources") {
            return refuse(500, ZitadelErrorCode.CONFIG_INVALID)
        }
        if (
            team != null &&
                ((team.required == true && principal.team == null) ||
                    (argument != null &&
                        (principal.team == null || principal.team?.value != arguments[argument])))
        ) {
            return refuse(403, ZitadelErrorCode.PERMISSION_MISSING)
        }
        if (!scopes.all { principal.hasScope(ZitadelScope.of(it)) }) {
            return refuse(
                403,
                ZitadelErrorCode.PERMISSION_MISSING,
                "insufficient_scope",
                scopes,
                scheme,
                bound,
            )
        }
        return checkLogin(access, principal, scopes, scheme)
    }

    private fun checkLogin(
        access: ZitadelPolicy,
        principal: ZitadelPrincipal,
        scopes: List<String>,
        scheme: String,
    ): ZitadelHttpResponse? {
        val login = access.login ?: return null
        val mfa = login.mfa == true
        if (!mfa && login.maxAgeSeconds == null && (login.acr == null || login.acr.isEmpty())) {
            return null
        }
        if (principal.kind == ZitadelPrincipalKind.SERVICE) {
            return refuse(403, ZitadelErrorCode.PERMISSION_MISSING)
        }
        val mfaValues: List<String> =
            options.mfaAcrValues ?: auth.options().mfaAcrValues ?: listOf("mfa")
        val assurance = ZitadelAssurance(mfa, login.maxAgeSeconds, login.acr)
        val now = auth.services().clock.now()
        if (
            assurance.met(
                principal.acr,
                principal.amr,
                principal.authTime,
                now,
                auth.config().leeway(),
                mfaValues,
            )
        ) {
            return null
        }
        val acr: List<String>? =
            if (assurance.acr.isNotEmpty()) {
                assurance.acr
            } else if (mfa) {
                mfaValues
            } else {
                null
            }
        return refuseChallenged(
            401,
            ZitadelErrorCode.ASSURANCE_REQUIRED,
            ZitadelChallenge.builder()
                .error("insufficient_user_authentication")
                .scope(if (scopes.isEmpty()) null else scopes)
                .acrValues(acr)
                .maxAgeSeconds(login.maxAgeSeconds),
            true,
            scheme,
            access.proof == ZitadelProof.DPOP,
        )
    }

    private fun load(token: String?, context: Map<String, String>?): ListFilter.Rules {
        if (options.rulesPerRequest) {
            return try {
                list(token, null)
            } catch (e: RuntimeException) {
                if (context == null) {
                    throw e
                }
                list(token, context)
            }
        }
        val known = cachedRules
        if (known != null) {
            return known
        }
        try {
            val fresh = list(null, null)
            cachedRules = fresh
            return fresh
        } catch (e: RuntimeException) {
            val scope = context ?: throw e
            return sessionRulesFor(scope)
        }
    }

    private fun sessionRulesFor(context: Map<String, String>): ListFilter.Rules =
        synchronized(sessionRules) {
            val session = context["mcp-session-id"]
            sessionRules[session]
                ?: run {
                    val found = list(null, context)
                    if (sessionRules.size == MAX_SESSION_RULES) {
                        val first = sessionRules.keys.iterator().next()
                        sessionRules.remove(first)
                    }
                    sessionRules[session] = found
                    found
                }
        }

    private fun list(token: String?, context: Map<String, String>?): ListFilter.Rules {
        val resources =
            ArrayList<ListFilter.Entry>(
                entries("resources/list", "resources", "uri", token, context),
            )
        val tools = entries("tools/list", "tools", "name", token, context)
        val prompts = entries("prompts/list", "prompts", "name", token, context)
        resources.addAll(
            entries("resources/templates/list", "resourceTemplates", "uriTemplate", token, context),
        )
        return ListFilter.Rules(tools, prompts, resources)
    }

    private fun entries(
        method: String,
        field: String,
        key: String,
        token: String?,
        context: Map<String, String>?,
    ): List<ListFilter.Entry> {
        val out = ArrayList<ListFilter.Entry>()
        var cursor: Any? = null
        repeat(ListFilter.MAX_PAGES) {
            val result =
                call(
                    method,
                    if (cursor == null) emptyMap() else mapOf("cursor" to cursor),
                    token,
                    context,
                )
            for (item in Json.list(result[field])) {
                val fields = Json.map(item)
                val name = fields[key].toString()
                var match: (String) -> Boolean = { other -> other == name }
                if (key == "uriTemplate") {
                    val pattern = Address.template(name)
                    val routes: List<(String) -> Boolean> =
                        options.resourceTemplates.map { one -> one(name) }
                    match = { other ->
                        other == name ||
                            (other.length <= 4096 &&
                                (pattern.matcher(other).matches() || routes.any { r -> r(other) }))
                    }
                }
                val declared = fields["arguments"]
                val names: List<String> =
                    if (declared is List<*>) {
                        declared.map { d -> Json.map(d)["name"].toString() }
                    } else {
                        properties(fields["inputSchema"])
                    }
                out.add(
                    ListFilter.Entry(
                        match,
                        fields["_meta"],
                        if (key == "uri") name else null,
                        names,
                    ),
                )
            }
            cursor = result["nextCursor"]
            if (cursor == null) {
                return out
            }
        }
        throw ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE)
    }

    private fun call(
        method: String,
        params: Map<String, Any?>,
        token: String?,
        context: Map<String, String>?,
    ): Map<String, Any?> {
        var answered = post(method, params, context ?: emptyMap(), token)
        if (answered == null) {
            val modern = LinkedHashMap<String, Any?>(params)
            modern["_meta"] =
                mapOf(
                    "io.modelcontextprotocol/protocolVersion" to MODERN,
                    "io.modelcontextprotocol/clientInfo" to
                        mapOf("name" to "zitadel-endpoint", "version" to "1"),
                    "io.modelcontextprotocol/clientCapabilities" to emptyMap<String, Any>(),
                )
            answered =
                post(
                    method,
                    modern,
                    mapOf("mcp-protocol-version" to MODERN, "mcp-method" to method),
                    token,
                )
        }
        return answered ?: throw ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE)
    }

    private fun post(
        method: String,
        params: Map<String, Any?>,
        headers: Map<String, String>,
        token: String?,
    ): Map<String, Any?>? {
        var request =
            ZitadelHttpRequest.of("POST", options.resourceUrl.value)
                .withHeader("accept", "application/json, text/event-stream")
                .withHeader("content-type", "application/json")
                .withHeader("host", Urls.host(resource))
        for ((name, value) in headers) {
            request = request.withHeader(name, value)
        }
        var principal: ZitadelPrincipal? = null
        if (token != null) {
            request = request.withHeader("authorization", "Bearer $token")
            principal = verify(token)
        }
        request =
            request.withBody(
                Json.write(
                    mapOf(
                        "jsonrpc" to "2.0",
                        "id" to UUID.randomUUID().toString(),
                        "method" to method,
                        "params" to params,
                    ),
                ),
            )
        val response = handler.handle(request, principal)
        val text = ListFilter.withoutMark(response.text())
        val type = response.header("content-type")
        val data: List<String> =
            if (type != null && type.startsWith("text/event-stream")) {
                text.lines().filter { it.startsWith("data:") }.map { it.substring(5) }
            } else {
                listOf(text)
            }
        for (one in data) {
            val answer: Map<String, Any?> =
                if (one.all { Character.isWhitespace(it) }) emptyMap()
                else Json.map(Json.parseAnswer(one.strip()))
            if (answer["result"] != null) {
                return Json.map(answer["result"])
            }
            val code = Json.map(answer["error"])["code"]
            if (code is Number && code.toInt() == -32601) {
                return emptyMap()
            }
        }
        return null
    }

    private fun unavailable(code: ZitadelErrorCode): ZitadelHttpResponse = retryLater(503, code)

    private fun retryLater(status: Int, code: ZitadelErrorCode): ZitadelHttpResponse =
        ZitadelRefuse.of(status, code, emptyList(), mapOf("retry-after" to "5"), false, null)
            .toResponse()

    private fun misspelled(value: Any?, names: List<String>): Boolean {
        if (value is List<*>) {
            return value.any { misspelled(it, names) }
        }
        if (value !is Map<*, *>) {
            return false
        }
        return value.entries.any { e ->
            val key = e.key.toString()
            (!names.contains(key) && names.any { n -> Message.fold(n) == Message.fold(key) }) ||
                misspelled(e.value, names)
        }
    }

    private fun properties(schema: Any?): List<String> {
        val out = ArrayList<String>()
        if (schema is Map<*, *>) {
            out.addAll(Json.map(Json.map(schema)["properties"]).keys)
            schema.values.forEach { out.addAll(properties(it)) }
        } else if (schema is List<*>) {
            schema.forEach { out.addAll(properties(it)) }
        }
        return out
    }

    private fun mapped(mapping: Any?): List<String> {
        val out = ArrayList<String>()
        for (path in MAPPED_PATHS.findAll(Json.write(mapping))) {
            for (name in MAPPED_NAMES.findAll(path.groupValues[1])) {
                out.add(name.value)
            }
        }
        return out
    }

    private fun entryOf(method: String, params: Map<String, Any?>): Array<String>? {
        val ref = Coaz.objectOf(params["ref"])
        return when (method) {
            "tools/call" -> arrayOf("tools", "name")
            "prompts/get" -> arrayOf("prompts", "name")
            "resources/read",
            "resources/subscribe",
            "resources/unsubscribe" -> arrayOf("resources", "uri")
            "completion/complete" ->
                if (ref["type"] == "ref/prompt") {
                    arrayOf("prompts", "ref.name")
                } else {
                    arrayOf("resources", "ref.uri")
                }
            else -> null
        }
    }

    /** One message that is answered by the server, with the rules that it must meet. */
    private class Decision(val message: Map<String, Any?>, val mappings: List<Any?>)

    companion object {
        /**
         * Options of an endpoint for the resource [resourceUrl], which must be https or a loopback
         * address.
         */
        fun options(resourceUrl: ZitadelResourceUrl): Options = Options(resourceUrl)

        private const val EXPOSED = "Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce"
        private const val ALLOWED =
            "Authorization, Content-Type, Accept, DPoP, Last-Event-ID, Mcp-Session-Id, " +
                "Mcp-Protocol-Version, Mcp-Method, Mcp-Name"
        private const val SESSION_SECONDS = 24L * 60 * 60
        private const val MAX_ANONYMOUS = 1000
        private const val IDLE_SECONDS = 30L * 60
        private const val MAX_SESSION_RULES = 100
        private const val MODERN = "2026-07-28"

        private val PARAMETER_HEADER = Regex("""(?i)mcp-param-[!#$%&'*+.^_`|~0-9a-z-]+""")
        private val ORIGIN_SHAPE = Regex("""(?i)[a-z][a-z0-9+.-]*://[^/?#@\\]+""")
        private val MAPPED_PATHS =
            Regex(
                """arguments((?:\??\.\??[A-Za-z_]\w*|\[\s*\\?["'][^"'\\]*\\?["']\s*\])+)""",
            )
        private val MAPPED_NAMES = Regex("""[A-Za-z_]\w*""")

        private fun subscribed(message: Map<String, Any?>): List<Map<String, Any?>>? {
            if (message["method"] != "subscriptions/listen") {
                return listOf(message)
            }
            val notifications = Coaz.objectOf(message["params"])["notifications"]
            if (notifications != null && notifications !is Map<*, *>) {
                return null
            }
            val uris: Any? = Json.map(notifications)["resourceSubscriptions"] ?: emptyList<Any?>()
            if (uris !is List<*> || uris.size > 19 || uris.any { it !is String }) {
                return null
            }
            val out = ArrayList<Map<String, Any?>>()
            out.add(message)
            for (uri in uris) {
                out.add(
                    Json.of(
                        "id",
                        message["id"],
                        "method",
                        "resources/subscribe",
                        "params",
                        mapOf("uri" to uri),
                    ),
                )
            }
            return out
        }

        private fun asServed(message: Map<String, Any?>): List<Map<String, Any?>> {
            val params = Coaz.objectOf(message["params"])
            val uri = params["uri"] as? String
            val normal = if (uri == null) null else Urls.href(uri)
            if (normal == null || normal == params["uri"]) {
                return listOf(message)
            }
            val copy = LinkedHashMap<String, Any?>(params)
            copy["uri"] = normal
            val served = LinkedHashMap<String, Any?>(message)
            served["params"] = copy
            return when (message["method"].toString()) {
                "resources/read" -> listOf(served)
                "resources/subscribe",
                "resources/unsubscribe" -> listOf(message, served)
                else -> listOf(message)
            }
        }

        private fun String.strip(): String = trim { Character.isWhitespace(it) }
    }
}
