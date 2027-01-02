import Foundation

/// The caller of a request, which the endpoint gives to the MCP server.
public struct ZitadelMcpAuthInfo: Sendable, CustomStringConvertible, CustomReflectable {
    public var token: ZitadelAccessToken
    public var principal: ZitadelPrincipal
    public var calls: [String: ZitadelToolCall]

    public var clientId: String { principal.clientId?.value ?? "" }
    public var scopes: [String] { principal.scopes.map(\.value) }
    public var expiresAt: Int? { principal.claims["exp"]?.int }
    public var description: String { "auth of \(principal)" }
    public var customMirror: Mirror { Mirror(self, children: ["principal": principal.description]) }
}

/// The MCP server behind the endpoint.
public protocol ZitadelMcpHandler: Sendable {
    func fetch(_ request: ZitadelHttpRequest, authInfo: ZitadelMcpAuthInfo?) async throws -> ZitadelHttpResponse
}

public struct ZitadelMcpEndpointOptions: Sendable {
    public var resourceURL: ZitadelResourceUrl
    public var metadataURL: String?
    public var verifier: (any ZitadelTokenVerifier)?
    public var audiences: [ZitadelAudience]?
    public var scopes: [ZitadelScope]
    public var callers: [ZitadelPrincipalKind]
    public var bodyLimit: Int
    public var hosts: [String]?
    public var origins: [String]
    public var anonymousListing: Bool?
    public var visibleToEveryone: Bool
    public var rulesPerRequest: Bool
    public var mfaAcrValues: [String]?
    public var proofs: [any ZitadelProofChecker]

    public init(
        resourceURL: ZitadelResourceUrl, metadataURL: String? = nil, verifier: (any ZitadelTokenVerifier)? = nil,
        audiences: [ZitadelAudience]? = nil, scopes: [ZitadelScope] = [], callers: [ZitadelPrincipalKind] = [.user],
        bodyLimit: Int = 1024 * 1024, hosts: [String]? = nil, origins: [String] = [], anonymousListing: Bool? = nil,
        visibleToEveryone: Bool = false, rulesPerRequest: Bool = false, mfaAcrValues: [String]? = nil,
        proofs: [any ZitadelProofChecker] = []
    ) {
        self.resourceURL = resourceURL
        self.metadataURL = metadataURL
        self.verifier = verifier
        self.audiences = audiences
        self.scopes = scopes
        self.callers = callers
        self.bodyLimit = bodyLimit
        self.hosts = hosts
        self.origins = origins
        self.anonymousListing = anonymousListing
        self.visibleToEveryone = visibleToEveryone
        self.rulesPerRequest = rulesPerRequest
        self.mfaAcrValues = mfaAcrValues
        self.proofs = proofs
    }
}

// With the question about the server, one call stays within one batch of 20.
private let maxSubscriptions = 19
// What a browser needs of an answer, and what it can send.
private let exposedHeaders = "Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce"
private let allowedHeaders =
    "Authorization, Content-Type, Accept, DPoP, Last-Event-ID, Mcp-Session-Id, "
    + "Mcp-Protocol-Version, Mcp-Method, Mcp-Name"
private let sessionSeconds = 24 * 60 * 60
// The most sessions without a token, and how long an unused one counts.
private let maxAnonymous = 1000
private let idleSeconds = 30.0 * 60
// An unknown name reads the rules again at most this often.
private let relistSeconds = 1.0
private let maxSessionRules = 100
private let maxOwnedSessions = 100
private let modernProtocol = "2026-07-28"

private func misspelled(_ value: ZitadelJSON, _ names: [String]) -> Bool {
    switch value {
    case .array(let list): return list.contains { misspelled($0, names) }
    case .object(let object):
        return object.contains { key, item in
            (!names.contains(key) && names.contains { foldKey($0) == foldKey(key) }) || misspelled(item, names)
        }
    default: return false
    }
}

private func properties(_ schema: ZitadelJSON?) -> [String] {
    switch schema {
    case .array(let list): return list.flatMap(properties)
    case .object(let object):
        return (object["properties"]?.object?.keys ?? []) + object.flatMap { properties($0.1) }
    default: return []
    }
}

private func ownerOf(_ principal: ZitadelPrincipal?) -> String {
    guard let principal else { return "anonymous" }
    let claims = principal.claims
    let client = claims["client_id"]?.string ?? claims["azp"]?.string
    let scopes = principal.scopes.map(\.value).sorted()
    let roles = principal.roles().map(\.value).sorted()
    return ZitadelJSON.array([
        .string(principal.kind.rawValue), claims["iss"] ?? .null, client.map(ZitadelJSON.string) ?? .null,
        .string(principal.id.value), .array(scopes.map { ZitadelJSON.string($0) }),
        .array(roles.map { ZitadelJSON.string($0) }), principal.team.map { ZitadelJSON.string($0.value) } ?? .null,
    ]).text()
}

private struct OwnedSession {
    let key: String
    let session: String
}

private func ownedSessions(_ text: String?) -> [OwnedSession] {
    guard let text, let list = (try? zitadelParseStrict(text))?.array else { return [] }
    return list.compactMap { item in
        guard let pair = item.array, pair.count == 2, let key = pair[0].string, let session = pair[1].string else {
            return nil
        }
        return OwnedSession(key: key, session: session)
    }
}

private func encodeOwnedSessions(_ list: [OwnedSession]) -> String {
    ZitadelJSON.array(list.map { one in ZitadelJSON.array([.string(one.key), .string(one.session)]) }).text()
}

private func entryOf(_ method: String, _ params: ZitadelJSONObject) -> (list: ZitadelListKind, name: ZitadelJSON?)? {
    switch method {
    case "tools/call": return (.tools, params["name"])
    case "prompts/get": return (.prompts, params["name"])
    case "resources/read", "resources/subscribe", "resources/unsubscribe": return (.resources, params["uri"])
    case "completion/complete":
        let ref = params["ref"]
        return ref?["type"]?.string == "ref/prompt" ? (.prompts, ref?["name"]) : (.resources, ref?["uri"])
    default: return nil
    }
}

private func subscribed(_ message: ZitadelJSON) -> [ZitadelJSON]? {
    guard message["method"]?.string == "subscriptions/listen" else { return [message] }
    let notifications = message["params"]?["notifications"]
    if let notifications, notifications.object == nil { return nil }
    let found = notifications?["resourceSubscriptions"]
    var uris: [String] = []
    if let found, found != .null {
        guard let list = found.array, let strings = found.strings, strings.count == list.count else { return nil }
        uris = strings
    }
    if uris.count > maxSubscriptions { return nil }
    return [message]
        + uris.map {
            .object(
                ZitadelJSONObject([
                    ("id", message["id"] ?? .null), ("method", "resources/subscribe"),
                    ("params", ["uri": .string($0)]),
                ]))
        }
}

private func preflight(_ request: ZitadelHttpRequest) -> ZitadelHttpResponse {
    let asked = (request.headers["access-control-request-headers"] ?? "").split(separator: ",")
        .map { $0.trimmingCharacters(in: .whitespaces) }
        // A header for one argument of a tool. Its name is only known from the request.
        .filter { $0.wholeMatch(of: /(?i)mcp-param-[!#$%&'*+.^_`|~0-9a-z-]+/) != nil }
    var headers = ZitadelHeaders()
    headers.set("access-control-allow-methods", "GET, POST, DELETE")
    headers.set("access-control-allow-headers", ([allowedHeaders] + asked).joined(separator: ", "))
    headers.set("access-control-max-age", "600")
    return ZitadelHttpResponse(status: 204, headers: headers)
}

// The rules and the sessions that one endpoint remembers.
private actor McpMemory {
    var rules: Task<McpRules, any Error>?
    var sessionRules: [(String, Task<McpRules, any Error>)] = []
    var relisted = Date.distantPast
    // The sessions that were opened without a token, and when each was last used.
    var anonymous: [String: (session: String, seen: Date, use: Int)] = [:]
    // Orders the sessions that were used in the same instant.
    var uses = 0

    func changed() {
        rules = nil
        sessionRules = []
    }

    func shared(_ make: @escaping @Sendable () async throws -> McpRules) async throws -> McpRules {
        let task = rules ?? Task { try await make() }
        rules = task
        do {
            return try await task.value
        } catch {
            if rules == task { rules = nil }
            throw error
        }
    }

    func inSession(_ session: String, _ make: @escaping @Sendable () async throws -> McpRules) async throws -> McpRules
    {
        let task = sessionRules.first { $0.0 == session }?.1 ?? Task { try await make() }
        if !sessionRules.contains(where: { $0.0 == session }) {
            if sessionRules.count == maxSessionRules { sessionRules.removeFirst() }
            sessionRules.append((session, task))
        }
        do {
            return try await task.value
        } catch {
            sessionRules.removeAll { $0.1 == task }
            throw error
        }
    }

    func mayRelist(_ now: Date) -> Bool {
        guard now.timeIntervalSince(relisted) >= relistSeconds else { return false }
        relisted = now
        rules = nil
        return true
    }

    func forget(_ key: String) { anonymous[key] = nil }

    func seen(_ key: String, _ now: Date) {
        uses += 1
        anonymous[key]?.seen = now
        anonymous[key]?.use = uses
    }

    // Adds a session without a token and returns the one that must end for it.
    func add(_ key: String, _ session: String, _ now: Date) -> (key: String, session: String)? {
        var oldest: (key: String, value: (session: String, seen: Date, use: Int))?
        for (name, value) in anonymous {
            if now.timeIntervalSince(value.seen) > idleSeconds {
                anonymous[name] = nil
            } else if oldest == nil || value.use < oldest!.value.use {
                oldest = (name, value)
            }
        }
        var evicted: (key: String, session: String)?
        if let oldest, anonymous[key] == nil, anonymous.count >= maxAnonymous {
            anonymous[oldest.key] = nil
            evicted = (oldest.key, oldest.value.session)
        }
        uses += 1
        anonymous[key] = (session, now, uses)
        return evicted
    }
}

/// Guards an MCP server with the access rules of its tools, prompts and resources.
public final class ZitadelMcpEndpoint: Sendable {
    private let auth: ZitadelAuth
    private let handler: any ZitadelMcpHandler
    private let options: ZitadelMcpEndpointOptions
    private let resource: ZitadelURL
    private let metadataURL: String
    private let hosts: Set<String>
    private let origins: Set<String>
    private let urlQuestions: ZitadelUrlQuestions
    private let memory = McpMemory()

    public init(_ auth: ZitadelAuth, _ handler: any ZitadelMcpHandler, _ options: ZitadelMcpEndpointOptions) throws {
        let invalid = { (field: String) in ZitadelAuthError.config(field) }
        guard let resource = ZitadelURL(options.resourceURL.value),
            resource.scheme == "https" || resource.isLoopback
        else { throw invalid("resourceUrl") }
        let metadataURL =
            try options.metadataURL ?? ZitadelResourceDocument(resource: options.resourceURL, issuers: []).url
        guard ZitadelURL(metadataURL)?.origin == resource.origin else { throw invalid("metadataUrl") }
        guard options.bodyLimit >= 64 * 1024, options.bodyLimit <= 16 * 1024 * 1024 else { throw invalid("bodyLimit") }
        guard !options.callers.isEmpty else { throw invalid("callers") }
        // Without bearer tokens nothing is served to a caller without one.
        if schemeChecker(options.proofs) != nil, !allowsBearer(options.proofs), options.anonymousListing ?? true {
            throw invalid("anonymousListing")
        }
        var origins: Set<String> = [resource.origin]
        for one in options.origins {
            guard let origin = ZitadelURL(one)?.origin else { throw invalid("origins") }
            origins.insert(origin)
        }
        // Every token for a shared audience works at each server that accepts it.
        if (options.audiences ?? []).contains(where: { $0.value != options.resourceURL.value }) {
            auth.services.warn(ZitadelAuthError.config("audiences"))
        }
        self.auth = auth
        self.handler = handler
        self.options = options
        self.resource = resource
        self.metadataURL = metadataURL
        self.origins = origins
        hosts = Set((options.hosts ?? [resource.hostWithPort]).map { Self.hostOf($0, resource.scheme) })
        urlQuestions = try ZitadelUrlQuestions(auth, resourceURL: options.resourceURL.value)
    }

    public func serverCard(_ card: ZitadelServerCard) throws -> ZitadelHandler {
        try zitadelServerCard(options.resourceURL.value, card)
    }

    public func aiCatalog(_ cards: [String]? = nil) -> ZitadelHandler {
        var path = resource.path
        while path.hasSuffix("/") { path.removeLast() }
        return zitadelAiCatalog(cards ?? ["\(resource.origin)\(path)/server-card"])
    }

    public func askURL(_ context: ZitadelToolContext, _ question: ZitadelUrlQuestion) async throws
        -> ZitadelUrlQuestionState
    {
        try await urlQuestions.ask(context, question)
    }

    public func urlAnswer(_ request: ZitadelHttpRequest) async throws -> ZitadelUrlAnswer {
        try await urlQuestions.answer(request)
    }

    /// The protected resource metadata of the server.
    public func metadata() async -> ZitadelHttpResponse {
        let scopes = await scopes().compactMap { try? ZitadelScope($0) }
        let document = try? ZitadelResourceDocument(
            resource: options.resourceURL, issuers: [auth.issuer.value], scopes: scopes, proofs: options.proofs)
        return document?.response ?? ZitadelHttpResponse(status: 500)
    }

    public func fetch(_ request: ZitadelHttpRequest) async -> ZitadelHttpResponse {
        shared(request, await withScopes(await serve(request)))
    }

    private func scopes() async -> [String] {
        let rules = try? await load(nil, nil)
        var out: [String] = []
        for one in options.scopes.map(\.value) where !out.contains(one) { out.append(one) }
        for entry in (rules?.tools ?? []) + (rules?.prompts ?? []) + (rules?.resources ?? []) {
            for scope in entry.meta[zitadelAccessKey]?["scopes"]?.strings ?? [] where !out.contains(scope) {
                out.append(scope)
            }
        }
        return out
    }

    private func withScopes(_ response: ZitadelHttpResponse) async -> ZitadelHttpResponse {
        guard response.status == 401, response.headers["www-authenticate"] != nil,
            !response.headers.values("www-authenticate").contains(where: { $0.contains("scope=\"") })
        else { return response }
        let scopes = await scopes()
        if scopes.isEmpty { return response }
        var out = response
        let fields = response.headers.values("www-authenticate")
        out.headers.remove("www-authenticate")
        for field in fields {
            out.headers.add(
                "www-authenticate",
                field.replacingOccurrences(
                    of: "resource_metadata=",
                    with: "scope=\"\(scopes.joined(separator: " "))\", resource_metadata="))
        }
        return out
    }

    private func shared(_ request: ZitadelHttpRequest, _ response: ZitadelHttpResponse) -> ZitadelHttpResponse {
        guard let origin = request.headers["origin"], allowsOrigin(origin),
            request.address?.path != ZitadelURL(metadataURL)?.path
        else { return response }
        var out = response
        out.headers.set("access-control-allow-origin", origin)
        out.headers.set("access-control-expose-headers", exposedHeaders)
        out.headers.add("vary", "Origin")
        return out
    }

    private func allowsOrigin(_ header: String) -> Bool {
        guard header.wholeMatch(of: /(?i)[a-z][a-z0-9+.-]*:\/\/[^\/?#@\\]+/) != nil,
            let origin = ZitadelURL(header)?.origin
        else { return false }
        return origins.contains(origin)
    }

    private static func hostOf(_ host: String, _ scheme: String) -> String {
        let port = scheme == "https" ? ":443" : ":80"
        let lower = host.lowercased()
        return lower.hasSuffix(port) ? String(lower.dropLast(port.count)) : lower
    }

    private func serve(_ request: ZitadelHttpRequest) async -> ZitadelHttpResponse {
        guard let url = request.address else { return ZitadelHttpResponse(status: 400) }
        if request.method == "GET", url.path == ZitadelURL(metadataURL)?.path { return await metadata() }
        let host = request.headers["host"] ?? url.hostWithPort
        if badHost(host) { return ZitadelHttpResponse(status: 400) }
        guard hosts.contains(Self.hostOf(host, resource.scheme)) else { return ZitadelHttpResponse(status: 421) }
        let origin = request.headers["origin"]
        if let origin, !allowsOrigin(origin) { return ZitadelHttpResponse(status: 403) }
        if origin != nil, request.method == "OPTIONS", request.headers["access-control-request-method"] != nil {
            return preflight(request)
        }
        var parsed: ZitadelJSON?
        if request.method == "POST" {
            if request.body.count > options.bodyLimit { return ZitadelHttpResponse(status: 413) }
            guard let text = String(data: request.body, encoding: .utf8),
                let value = try? zitadelParseStrict(text)
            else { return ZitadelHttpResponse(status: 400) }
            parsed = value
        }
        var added = ZitadelHeaders()
        var response = await handle(request, url, parsed, &added)
        response.headers.append(contentsOf: added)
        if parsed?["method"]?.string == "tools/call" { report(response) }
        return response
    }

    /// A refused call has an event too, with its reason.
    private func report(_ response: ZitadelHttpResponse) {
        var code = response.refusal
        if code == nil, response.status >= 400 { code = response.status >= 500 ? .serverUnavailable : .tokenInvalid }
        var attributes: [String: String] = [:]
        attributes[ZitadelAttributes.errorCode] = code?.rawValue
        auth.services.observe(ZitadelAttributes.spanMcpCall, attributes)
    }

    private func handle(
        _ request: ZitadelHttpRequest, _ url: ZitadelURL, _ message: ZitadelJSON?, _ added: inout ZitadelHeaders
    ) async -> ZitadelHttpResponse {
        var parsed = message
        var body = request.body
        let sent = readToken(request)
        let scheme = sent.scheme
        if sent.invalid {
            return refuse(400, .tokenInvalid, ZitadelChallenge(error: "invalid_request"), scheme)
        }
        var principal: ZitadelPrincipal?
        var token: ZitadelAccessToken?
        if let text = sent.token {
            do {
                let found = try ZitadelAccessToken(text)
                principal = try await verify(found)
                token = found
            } catch {
                let code = (error as? ZitadelAuthError)?.code ?? .serverUnavailable
                return code.isTemporary
                    ? unavailable(code) : refuse(401, code, ZitadelChallenge(error: "invalid_token"), scheme)
            }
            if let refused = await checkProofs(request, url, scheme, principal!, &added) { return refused }
        } else if request.headers["authorization"]?.isEmpty == false {
            return refuse(401, .loginRequired)
        }
        let session = request.headers["mcp-session-id"]
        var calls: [String: ZitadelToolCall] = [:]
        var context: McpContext?
        let version = request.headers["mcp-protocol-version"]
        let anonymous = options.anonymousListing ?? true
        func authInfo(_ calls: [String: ZitadelToolCall] = [:]) -> ZitadelMcpAuthInfo? {
            guard let principal, let token else { return nil }
            return ZitadelMcpAuthInfo(token: token, principal: principal, calls: calls)
        }
        if request.method == "POST" {
            guard let posted = parsed, posted.array == nil else { return ZitadelHttpResponse(status: 400) }
            if let method = posted["method"]?.string, listings[method] != nil, posted["params"]?["cursor"] != nil,
                var object = posted.object, var params = posted["params"]?.object
            {
                params["cursor"] = nil
                object["params"] = .object(params)
                parsed = .object(object)
                body = Data(ZitadelJSON.object(object).text().utf8)
            }
            let one = parsed ?? .null
            var stranger: ZitadelHttpResponse?
            if let session {
                stranger = await checkSession(session, principal)
                if stranger == nil { context = McpContext(session: session, version: version) }
            }
            if one["method"]?.string == "tools/call" {
                calls[(one["id"] ?? .null).text()] = ZitadelToolCall(
                    name: one["params"]?["name"] ?? .null, arguments: one["params"]?["arguments"] ?? .null)
            }
            guard let targets = subscribed(one) else { return ZitadelHttpResponse(status: 400) }
            for target in targets {
                if let refused = await check(target, principal, authInfo(), context, scheme) {
                    return refused.status == 503 ? (stranger ?? refused) : refused
                }
            }
            if let stranger { return stranger }
        } else if principal == nil, !(anonymous && (request.method == "GET" || request.method == "DELETE")) {
            return refuse(401, .loginRequired)
        } else {
            if let principal, let refused = await checkCaller(principal, scheme) { return refused }
            if let session {
                if let stranger = await checkSession(session, principal) { return stranger }
                context = McpContext(session: session, version: version)
            }
        }
        var forwarded = request
        if scheme == "DPoP", let token { forwarded.headers.set("authorization", "Bearer \(token.reveal())") }
        forwarded.body = body
        let answer: ZitadelHttpResponse
        do {
            answer = try await handler.fetch(forwarded, authInfo: authInfo(calls))
        } catch {
            return ZitadelHttpResponse(status: 500)
        }
        if request.method == "DELETE", let session, answer.ok { await memory.forget(sessionKey(session)) }
        if let made = answer.headers["mcp-session-id"], made != session,
            let refused = await bindSession(made, principal)
        {
            return refused
        }
        if let made = answer.headers["mcp-session-id"], made != session, let principal {
            await track(made, principal)
        }
        let method = parsed?["method"]?.string ?? ""
        return await ListFilter(endpoint: self).filtered(
            answer,
            Asked(
                listing: listings[method], principal: principal, listAs: authInfo(), context: context,
                id: parsed?["id"]))
    }

    private func sessionKey(_ session: String) -> String {
        "zitadel:mcp:session:" + sha256(Data(session.utf8)).map { String(format: "%02x", $0) }.joined()
    }

    private func checkSession(_ session: String, _ principal: ZitadelPrincipal?) async -> ZitadelHttpResponse? {
        let mine = ownerOf(principal)
        let unknown = ZitadelHttpResponse(status: 404)
        let key = sessionKey(session)
        let cache = auth.services.cache
        do {
            let owner = try await cache.get(key)
            if owner == mine, principal != nil {
                await memory.forget(key)
                return await bindSession(session, principal)
            }
            if owner != "anonymous" { return unknown }
            return try await auth.services.locker.withLock(key, leaseSeconds: 10, waitSeconds: 5) {
                () async throws -> ZitadelHttpResponse? in
                let now = try await cache.get(key)
                if now != "anonymous", now != mine { return unknown }
                var callerAllowed = true
                if let principal { callerAllowed = await self.checkCaller(principal) == nil }
                if callerAllowed {
                    try await cache.put(key, mine, lifeSeconds: sessionSeconds)
                    if principal != nil {
                        await self.memory.forget(key)
                    } else {
                        await self.memory.seen(key, self.auth.services.clock.now())
                    }
                }
                return nil
            }
        } catch {
            auth.services.warn(error)
            return unavailable(.serverUnavailable)
        }
    }

    private func bindSession(_ session: String, _ principal: ZitadelPrincipal?) async -> ZitadelHttpResponse? {
        let key = sessionKey(session)
        do {
            try await auth.services.cache.put(key, ownerOf(principal), lifeSeconds: sessionSeconds)
        } catch {
            auth.services.warn(error)
            return unavailable(.serverUnavailable)
        }
        if principal == nil, let evicted = await memory.add(key, session, auth.services.clock.now()) {
            await close(evicted.key, evicted.session)
        }
        return nil
    }

    private func track(_ session: String, _ principal: ZitadelPrincipal) async {
        let cache = auth.services.cache
        let locker = auth.services.locker
        let key = sessionKey(session)
        let owner = sha256(Data(ownerOf(principal).utf8)).map { String(format: "%02x", $0) }.joined()
        let name = "zitadel:mcp:owned:" + owner
        do {
            let overflow = try await locker.withLock(name, leaseSeconds: 10, waitSeconds: 5) {
                () async throws -> [OwnedSession] in
                let text = try await cache.get(name)
                var list = ownedSessions(text)
                list.removeAll { $0.key == key }
                list.append(OwnedSession(key: key, session: session))
                let excess = max(0, list.count - maxOwnedSessions)
                let dropped = Array(list.prefix(excess))
                list.removeFirst(excess)
                try await cache.put(name, encodeOwnedSessions(list), lifeSeconds: sessionSeconds)
                return dropped
            }
            for one in overflow { await endOwned(one) }
        } catch {
            auth.services.warn(error)
        }
    }

    private func endOwned(_ one: OwnedSession) async {
        do {
            try await auth.services.cache.put(one.key, "closed", lifeSeconds: sessionSeconds)
        } catch {
            auth.services.warn(error)
            return
        }
        var headers = ZitadelHeaders()
        headers.set("mcp-session-id", one.session)
        _ = try? await handler.fetch(
            ZitadelHttpRequest(method: "DELETE", url: options.resourceURL.value, headers: headers), authInfo: nil)
    }

    private func close(_ key: String, _ session: String) async {
        let cache = auth.services.cache
        do {
            let closed = try await auth.services.locker.withLock(key, leaseSeconds: 10, waitSeconds: 5) {
                () async throws -> Bool in
                guard try await cache.get(key) == "anonymous" else { return false }
                try await cache.put(key, "closed", lifeSeconds: sessionSeconds)
                return true
            }
            guard closed else { return }
            var headers = ZitadelHeaders()
            headers.set("mcp-session-id", session)
            _ = try await handler.fetch(
                ZitadelHttpRequest(method: "DELETE", url: options.resourceURL.value, headers: headers), authInfo: nil)
        } catch {
            auth.services.warn(error)
        }
    }

    private func verify(_ token: ZitadelAccessToken) async throws -> ZitadelPrincipal {
        let given = options.audiences ?? []
        let audiences = given.isEmpty ? [try ZitadelAudience(options.resourceURL.value)] : given
        return try await (options.verifier ?? auth.tokenVerifier).verify(
            token, expecting: ZitadelExpectation(issuer: auth.issuer, audiences: audiences))
    }

    private func unavailable(_ code: ZitadelErrorCode, status: Int = 503) -> ZitadelHttpResponse {
        var headers = ZitadelHeaders()
        headers.set("retry-after", "5")
        var response = ZitadelRefuse(status: status, code: code, headers: headers).response
        response.refusal = code
        return response
    }

    private func checkProofs(
        _ request: ZitadelHttpRequest, _ url: ZitadelURL, _ scheme: String, _ principal: ZitadelPrincipal,
        _ added: inout ZitadelHeaders
    ) async -> ZitadelHttpResponse? {
        var seen = request
        let path = schemeChecker(options.proofs) == nil ? url.path : resource.path
        seen.url = url.origin + path + (url.query.map { "?\($0)" } ?? "")
        do {
            let binding = try await checkBinding(
                seen, address: options.resourceURL.value, scheme: scheme, claims: principal.claims,
                checkers: options.proofs)
            added.append(contentsOf: binding.headers)
            guard let refused = binding.refusal else { return nil }
            return refused.status != 401
                ? unavailable(refused.code, status: refused.status)
                : refuse(401, refused.code, ZitadelChallenge(error: refused.name), scheme)
        } catch {
            return unavailable(.serverUnavailable)
        }
    }

    private func refuse(
        _ status: Int, _ code: ZitadelErrorCode, _ values: ZitadelChallenge? = nil, _ scheme: String = "",
        bound: Bool = false
    ) -> ZitadelHttpResponse {
        var fields = values ?? ZitadelChallenge()
        fields.resourceMetadata = metadataURL
        var challenges: [ZitadelChallenge] = []
        if status == 401 || values != nil {
            let all = bindingChallenges(fields, scheme: scheme, checkers: options.proofs)
            challenges =
                bound
                ? all.filter { $0.scheme == "DPoP" }.map { one in
                    var out = fields
                    out.scheme = "DPoP"
                    out.algs = one.algs
                    return out
                }
                : all
        }
        var response = ZitadelRefuse(
            status: status, code: code, challenges: challenges, problemDetails: status == 500
        ).response
        response.refusal = code
        return response
    }

    private func checkCaller(_ principal: ZitadelPrincipal, _ scheme: String = "", bound: Bool = false) async
        -> ZitadelHttpResponse?
    {
        guard options.callers.contains(principal.kind) else { return refuse(403, .permissionMissing) }
        do {
            guard try await scopesAllowed(options.scopes.map(\.value), principal) else {
                return refuse(
                    403, .permissionMissing,
                    ZitadelChallenge(error: "insufficient_scope", scope: options.scopes.map(\.value)), scheme,
                    bound: bound)
            }
        } catch {
            return unavailable((error as? ZitadelAuthError)?.code ?? .serverUnavailable)
        }
        return nil
    }

    private func isCaller(_ access: ZitadelPolicy, _ principal: ZitadelPrincipal) -> Bool {
        options.callers.contains(principal.kind) && (access.callers ?? options.callers).contains(principal.kind)
    }

    private func check(
        _ message: ZitadelJSON, _ principal: ZitadelPrincipal?, _ listAs: ZitadelMcpAuthInfo?,
        _ context: McpContext?, _ scheme: String
    ) async -> ZitadelHttpResponse? {
        let method = message["method"]?.string
        let params = message["params"]?.object ?? ZitadelJSONObject()
        let anonymousListing = options.anonymousListing ?? true
        let denied = { principal == nil ? self.refuse(401, .loginRequired) : self.refuse(403, .permissionMissing) }
        guard let method, let named = entryOf(method, params) else {
            let unknown = method.map { !openMethods.contains($0) && !$0.hasPrefix("notifications/") } ?? false
            if unknown, ["name", "uri", "ref"].contains(where: { params[$0] != nil }) { return denied() }
            let anonymous =
                anonymousListing && (method.map { openMethods.contains($0) || $0.hasPrefix("notifications/") } ?? false)
            if let principal { return await checkCaller(principal, scheme) }
            return anonymous ? nil : refuse(401, .loginRequired)
        }
        var entries: [ZitadelPolicy] = []
        var names: [String] = []
        do {
            let loadAs = principal == nil ? nil : listAs
            var rules = try await load(loadAs, context)
            var forms = named.name?.string.map { [$0] } ?? []
            let normal = named.list == .resources ? forms.first.flatMap(normalizedHref) : nil
            if let normal { forms.append(normal) }
            func find() -> [McpEntry] { rules[named.list].filter { entry in forms.contains { entry.match($0) } } }
            var matches = find()
            if matches.isEmpty, !options.rulesPerRequest, await memory.mayRelist(auth.services.clock.now()) {
                rules = try await load(loadAs, context)
                matches = find()
            }
            let completion = method == "completion/complete"
            let served = completion ? nil : normal
            let written = named.list == .resources && !completion ? forms.first : nil
            let single = rules.resources.compactMap(\.address)
            let disguised =
                written.map { written in
                    !single.contains(written)
                        && (!readAsWritten(written) || single.contains { bareAddress($0) == bareAddress(written) })
                } ?? false
            if matches.isEmpty || disguised
                || (served.map { served in !matches.contains { $0.match(served) } } ?? false)
            {
                return denied()
            }
            for entry in matches {
                let access = try entry.meta[zitadelAccessKey].map(parseZitadelPolicy) ?? ZitadelPolicy()
                names += entry.names + (access.team?.argument.map { [$0] } ?? [])
                entries.append(access)
            }
        } catch let error as ZitadelAuthError where error.code == .configInvalid {
            auth.services.warn(error)
            return refuse(500, .configInvalid)
        } catch {
            auth.services.warn(error)
            return unavailable(.serverUnavailable)
        }
        let unprovable = entries.contains {
            ($0.proof == .dpop && schemeChecker(options.proofs) == nil)
                || ($0.public == true && !allowsBearer(options.proofs))
        }
        if principal == nil, unprovable {
            return refuse(401, .loginRequired, nil, scheme, bound: entries.contains { $0.proof == .dpop })
        }
        if unprovable {
            auth.services.warn(ZitadelAuthError.config("access"))
            return refuse(500, .configInvalid)
        }
        let arguments = params["arguments"]?.object ?? ZitadelJSONObject()
        for access in entries {
            if let refused = await apply(access, principal, arguments, named.list, scheme) { return refused }
        }
        let takes = method == "tools/call" || method == "prompts/get"
        return takes && misspelled(params["arguments"] ?? .null, names) ? ZitadelHttpResponse(status: 400) : nil
    }

    private func apply(
        _ access: ZitadelPolicy, _ principal: ZitadelPrincipal?, _ arguments: ZitadelJSONObject,
        _ list: ZitadelListKind, _ scheme: String
    ) async -> ZitadelHttpResponse? {
        if access.public == true {
            guard let principal else { return nil }
            return await checkCaller(principal, scheme)
        }
        let bound = access.proof == .dpop
        var scopes: [String] = []
        for scope in options.scopes.map(\.value) + (access.scopes ?? []) where !scopes.contains(scope) {
            scopes.append(scope)
        }
        let listed = scopes.isEmpty ? nil : scopes
        guard let principal else {
            return refuse(
                401, .loginRequired, listed.map { ZitadelChallenge(scope: $0) }, scheme, bound: bound)
        }
        if bound, scheme != "DPoP" {
            return refuse(
                401, .proofInvalid, ZitadelChallenge(error: "invalid_token", scope: listed), scheme, bound: true)
        }
        guard isCaller(access, principal) else { return refuse(403, .permissionMissing) }
        do {
            guard try await rolesAllowed(access, principal) else { return refuse(403, .permissionMissing) }
        } catch {
            return unavailable((error as? ZitadelAuthError)?.code ?? .serverUnavailable)
        }
        if access.team?.argument != nil, list == .resources { return refuse(500, .configInvalid) }
        let team = principal.team?.value
        if (access.team?.required == true && team == nil)
            || (access.team?.argument.map { team == nil || arguments[$0]?.string != team } ?? false)
        {
            return refuse(403, .permissionMissing)
        }
        let scoped: Bool
        do {
            scoped = try await scopesAllowed(scopes, principal)
        } catch {
            return unavailable((error as? ZitadelAuthError)?.code ?? .serverUnavailable)
        }
        guard scoped else {
            return refuse(
                403, .permissionMissing, ZitadelChallenge(error: "insufficient_scope", scope: scopes), scheme,
                bound: bound)
        }
        return checkLogin(access, principal, scopes, scheme)
    }

    /// Asks the deciders of the application about a role or a scope, as the guards do. A decider that
    /// fails denies, and an outage stays an outage.
    private func permitted(_ principal: ZitadelPrincipal, _ subject: ZitadelSubject) async throws -> Bool {
        do {
            let answers = try await auth.permissions.decide([ZitadelQuestion(principal: principal, subject: subject)])
            return answers.first?.allowed == true
        } catch {
            if (error as? ZitadelAuthError)?.code.isTemporary == true { throw error }
            return false
        }
    }

    private func rolesAllowed(_ access: ZitadelPolicy, _ principal: ZitadelPrincipal) async throws -> Bool {
        for name in access.roles ?? [] {
            guard principal.team != nil, let role = try? ZitadelRole(name) else { return false }
            guard try await permitted(principal, .role(role)) else { return false }
        }
        return true
    }

    private func scopesAllowed(_ scopes: [String], _ principal: ZitadelPrincipal) async throws -> Bool {
        for name in scopes {
            guard let scope = try? ZitadelScope(name) else { return false }
            guard try await permitted(principal, .scope(scope)) else { return false }
        }
        return true
    }

    private func checkLogin(
        _ access: ZitadelPolicy, _ principal: ZitadelPrincipal, _ scopes: [String], _ scheme: String = ""
    ) -> ZitadelHttpResponse? {
        guard let login = access.login else { return nil }
        let assurance = ZitadelAssurance(
            mfa: login.mfa ?? false, maxAgeSeconds: login.maxAgeSeconds, acr: login.acr ?? [])
        if assurance.isEmpty { return nil }
        if principal.kind == .service { return refuse(403, .permissionMissing) }
        let mfaAcrValues = options.mfaAcrValues ?? auth.options.mfaAcrValues
        if assurance.isMet(
            acr: principal.acr, amr: principal.amr, authTime: principal.authTime, now: auth.services.clock.now(),
            leewaySeconds: auth.config.leewaySeconds, mfaAcrValues: mfaAcrValues)
        {
            return nil
        }
        let acr = !assurance.acr.isEmpty ? assurance.acr : assurance.mfa ? mfaAcrValues : []
        return refuse(
            401, .assuranceRequired,
            ZitadelChallenge(
                error: "insufficient_user_authentication", scope: scopes.isEmpty ? nil : scopes,
                acrValues: acr.isEmpty ? nil : acr, maxAgeSeconds: login.maxAgeSeconds),
            scheme, bound: access.proof == .dpop)
    }

    private func list(_ listAs: ZitadelMcpAuthInfo?, _ context: McpContext?) async throws -> McpRules {
        func all(_ method: String, _ field: String, _ key: String) async throws -> [McpEntry] {
            var out: [McpEntry] = []
            var cursor: ZitadelJSON?
            for _ in 0..<maxPages {
                var params = ZitadelJSONObject()
                if let cursor { params["cursor"] = cursor }
                let result = try await call(method, params, listAs, context)
                for item in result[field]?.array ?? [] {
                    let name = item[key]?.string ?? ""
                    let declared = item["arguments"]?.array
                    var match: @Sendable (String) -> Bool = { $0 == name }
                    if key == "uriTemplate" { match = uriTemplate(name) }
                    var names = properties(item["inputSchema"])
                    if let declared { names = declared.compactMap { $0["name"]?.string } }
                    out.append(
                        McpEntry(
                            match: match, meta: item["_meta"] ?? .null, address: key == "uri" ? name : nil,
                            names: names))
                }
                // A server can write the last cursor as `null`.
                guard let next = result["nextCursor"], next != .null else { return out }
                cursor = next
            }
            throw ZitadelAuthError(.serverUnavailable)
        }
        let tools = try await all("tools/list", "tools", "name")
        let prompts = try await all("prompts/list", "prompts", "name")
        let resources = try await all("resources/list", "resources", "uri")
        let templates = try await all("resources/templates/list", "resourceTemplates", "uriTemplate")
        return McpRules(tools: tools, prompts: prompts, resources: resources + templates)
    }

    // `nil` when the server did not answer the request.
    private func post(
        _ method: String, _ params: ZitadelJSONObject, _ extra: [(String, String)], _ listAs: ZitadelMcpAuthInfo?
    ) async throws -> ZitadelJSONObject? {
        var headers = ZitadelHeaders()
        headers.set("accept", "application/json, text/event-stream")
        headers.set("content-type", "application/json")
        headers.set("host", resource.hostWithPort)
        for (name, value) in extra { headers.set(name, value) }
        if let listAs { headers.set("authorization", "Bearer \(listAs.token.reveal())") }
        let body: ZitadelJSON = [
            "jsonrpc": "2.0", "id": .string(UUID().uuidString), "method": .string(method), "params": .object(params),
        ]
        let response = try await handler.fetch(
            ZitadelHttpRequest(
                method: "POST", url: options.resourceURL.value, headers: headers, body: Data(body.text().utf8)),
            authInfo: listAs)
        let text = response.text
        let data =
            response.headers["content-type"]?.hasPrefix("text/event-stream") == true
            ? text.components(separatedBy: "\n").filter { $0.hasPrefix("data:") }.map { String($0.dropFirst(5)) }
            : [text]
        for one in data {
            let trimmed = one.trimmingCharacters(in: .whitespacesAndNewlines)
            let answer = try ZitadelJSON.parse(trimmed.isEmpty ? "null" : trimmed)
            if let result = answer["result"] { return result.object ?? ZitadelJSONObject() }
            if answer["error"]?["code"]?.int == -32601 { return ZitadelJSONObject() }
        }
        return nil
    }
}

extension ZitadelMcpEndpoint: ListSource {
    var visibleToEveryone: Bool { options.visibleToEveryone }

    func changed() async { await memory.changed() }

    func warn(_ error: any Error) { auth.services.warn(error) }

    func load(_ listAs: ZitadelMcpAuthInfo?, _ context: McpContext?) async throws -> McpRules {
        if options.rulesPerRequest {
            do {
                return try await list(listAs, nil)
            } catch  where context != nil {
                return try await list(listAs, context)
            }
        }
        do {
            return try await memory.shared { try await self.list(nil, nil) }
        } catch  where context != nil {
            let found = context!
            return try await memory.inSession(found.session) { try await self.list(nil, found) }
        }
    }

    func call(_ method: String, _ params: ZitadelJSONObject, _ listAs: ZitadelMcpAuthInfo?, _ context: McpContext?)
        async throws -> ZitadelJSONObject
    {
        var session: [(String, String)] = []
        if let context {
            session.append(("mcp-session-id", context.session))
            if let version = context.version { session.append(("mcp-protocol-version", version)) }
        }
        if let answered = try await post(method, params, session, listAs) { return answered }
        var modern = params
        modern["_meta"] = [
            "io.modelcontextprotocol/protocolVersion": .string(modernProtocol),
            "io.modelcontextprotocol/clientInfo": ["name": "zitadel-endpoint", "version": "1"],
            "io.modelcontextprotocol/clientCapabilities": .object(ZitadelJSONObject()),
        ]
        let headers = [("mcp-protocol-version", modernProtocol), ("mcp-method", method)]
        guard let answered = try await post(method, modern, headers, listAs) else {
            throw ZitadelAuthError(.serverUnavailable)
        }
        return answered
    }

    func mayCall(_ meta: ZitadelJSON, _ principal: ZitadelPrincipal?, _ list: ZitadelListKind) async throws -> Bool {
        guard let access = try? meta[zitadelAccessKey].map(parseZitadelPolicy) ?? ZitadelPolicy() else { return false }
        if access.public == true { return true }
        guard let principal, !(access.team?.argument != nil && list == .resources) else { return false }
        let needsTeam = access.team?.required == true || access.team?.argument != nil
        guard isCaller(access, principal), !(needsTeam && principal.team == nil),
            !(principal.kind == .service && checkLogin(access, principal, []) != nil)
        else { return false }
        guard try await rolesAllowed(access, principal) else { return false }
        return try await scopesShown(options.scopes.map(\.value) + (access.scopes ?? []), principal)
    }

    /// A scope takes an entry out of a list only when the decider of the application answers scopes.
    /// Otherwise the entry stays listed, and the call refuses the missing scope with its challenge.
    private func scopesShown(_ scopes: [String], _ principal: ZitadelPrincipal) async throws -> Bool {
        guard auth.permissions.answersCustom(.scope) else { return true }
        for name in scopes {
            guard let scope = try? ZitadelScope(name) else { continue }
            guard try await permitted(principal, .scope(scope)) else { return false }
        }
        return true
    }
}
