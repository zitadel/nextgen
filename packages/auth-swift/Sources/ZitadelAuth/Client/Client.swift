import Foundation

private struct Stored: Sendable {
    var owner: String
    var server: String
    var issuer: String
    var clientId: String
    var scopes: [String]?
    var verifier: String?
    var access: String?
    var refresh: String?
    var expires: Int?
    var stepUps: Int?

    var json: ZitadelJSON {
        var out = ZitadelJSONObject([
            ("owner", .string(owner)), ("server", .string(server)), ("issuer", .string(issuer)),
            ("clientId", .string(clientId)),
        ])
        if let scopes { out["scopes"] = ZitadelJSON(scopes) }
        if let verifier { out["verifier"] = .string(verifier) }
        if let access { out["access"] = .string(access) }
        if let refresh { out["refresh"] = .string(refresh) }
        if let expires { out["expires"] = ZitadelJSON(expires) }
        if let stepUps { out["stepUps"] = ZitadelJSON(stepUps) }
        return .object(out)
    }

    init(
        owner: String, server: String, issuer: String, clientId: String, scopes: [String]? = nil,
        verifier: String? = nil, stepUps: Int? = nil
    ) {
        self.owner = owner
        self.server = server
        self.issuer = issuer
        self.clientId = clientId
        self.scopes = scopes
        self.verifier = verifier
        self.stepUps = stepUps
    }

    init?(_ json: ZitadelJSON) {
        guard let owner = json["owner"]?.string, let server = json["server"]?.string,
            let issuer = json["issuer"]?.string, let clientId = json["clientId"]?.string
        else { return nil }
        self.init(
            owner: owner, server: server, issuer: issuer, clientId: clientId, scopes: json["scopes"]?.strings,
            verifier: json["verifier"]?.string, stepUps: json["stepUps"]?.int)
        access = json["access"]?.string
        refresh = json["refresh"]?.string
        expires = json["expires"]?.int
    }
}

private let recordSeconds = 30 * 86_400
private let reservedScopes = ["urn:zitadel:", "team:", "idp:"]

private func canonical(_ server: String) -> String {
    guard let url = ZitadelURL(server) else { return server }
    var path = url.path
    if path.hasSuffix("/") { path.removeLast() }
    return url.origin + path + (url.query.map { "?\($0)" } ?? "")
}

public struct ZitadelMcpClientOptions: Sendable {
    public var registrations: [any ZitadelRegistration]?
    public var store: (any ZitadelTokenStore)?
    public var redirectURL: String?
    public var scopes: [ZitadelScope]
    public var serverScopes: [ZitadelScope]?
    public var allowedIssuers: [ZitadelIssuer]?
    public var maxStepUps: Int
    /// The origins of the MCP servers, such as `https://mcp.example.com`, that get the client
    /// ID and credential of the application. `http` is accepted on the own machine only.
    /// Default: none. It does not apply to `registrations`.
    public var appClientServers: [String]

    public init(
        registrations: [any ZitadelRegistration]? = nil, store: (any ZitadelTokenStore)? = nil,
        redirectURL: String? = nil, scopes: [ZitadelScope] = [], serverScopes: [ZitadelScope]? = nil,
        allowedIssuers: [ZitadelIssuer]? = nil, maxStepUps: Int = 2, appClientServers: [String] = []
    ) {
        self.appClientServers = appClientServers
        self.registrations = registrations
        self.store = store
        self.redirectURL = redirectURL
        self.scopes = scopes
        self.serverScopes = serverScopes
        self.allowedIssuers = allowedIssuers
        self.maxStepUps = maxStepUps
    }
}

// The origin of an entry of `appClientServers`, which names nothing but a server.
private func serverOrigin(_ entry: String) throws -> String {
    let refused = ZitadelAuthError.config("appClientServers")
    guard let url = ZitadelURL(entry), !entry.contains(where: { "?#*".contains($0) }), url.userInfo == nil,
        !url.host.isEmpty, url.path == "/" || url.path.isEmpty,
        url.scheme == "https" || (url.scheme == "http" && url.isLoopback)
    else { throw refused }
    return url.origin.lowercased()
}

/// Sends each request to a public address only. The transport must connect to
/// `pinnedAddress`, so that a second name lookup cannot reach a private network.
private struct GuardedClient: ZitadelHttpClient {
    let transport: any ZitadelHttpClient
    let allowedPrivate: [String]

    func send(_ request: ZitadelHttpRequest) async throws -> ZitadelHttpResponse {
        guard let url = request.address else { throw ZitadelAuthError(.serverRefused) }
        if allowedPrivate.contains(url.host) { return try await transport.send(request) }
        var host = url.host
        if host.hasPrefix("["), host.hasSuffix("]") { host = String(host.dropFirst().dropLast()) }
        let literal = host.contains(":") || host.allSatisfy { $0 == "." || ("0"..."9").contains($0) }
        guard url.scheme == "https", host != "localhost", url.userInfo == nil,
            !(literal && isPrivateAddress(host))
        else { throw ZitadelAuthError(.serverRefused) }
        let addresses = literal ? [host] : try resolveHost(host)
        guard let first = addresses.first, !addresses.contains(where: isPrivateAddress) else {
            throw ZitadelAuthError(.serverRefused)
        }
        var pinned = request
        pinned.pinnedAddress = first
        return try await transport.send(pinned)
    }
}

/// An MCP client that gets and renews the tokens of the servers it calls.
///
/// An own `services.http` of `ZitadelAuth` must connect to the `pinnedAddress` of a
/// request. The default client and `ZitadelPinnedHttpClient` do.
public final class ZitadelMcpClient: Sendable {
    private let auth: ZitadelAuth
    private let options: ZitadelMcpClientOptions
    private let store: any ZitadelTokenStore
    private let redirectURL: String
    private let registrations: [any ZitadelRegistration]
    private let sealer: ZitadelSealer
    private let services: ZitadelServices
    private let guarded: GuardedClient
    private let appClientServers: Set<String>

    public init(_ auth: ZitadelAuth, _ options: ZitadelMcpClientOptions = ZitadelMcpClientOptions()) throws {
        let redirectURL = options.redirectURL ?? auth.config.redirectURL
        guard let redirectURL, let url = ZitadelURL(redirectURL),
            url.scheme == "https" || url.isLoopback, !redirectURL.contains("#")
        else { throw ZitadelAuthError.config("redirectUrl") }
        if let registrations = options.registrations, registrations.isEmpty {
            throw ZitadelAuthError.config("registrations")
        }
        appClientServers = Set(try options.appClientServers.map(serverOrigin))
        self.auth = auth
        self.options = options
        self.redirectURL = redirectURL
        // Values are sealed with the configured secrets, so a shared store needs them.
        if auth.config.secrets?.isEmpty ?? true, let store = options.store, !(store is ZitadelMemoryTokenStore) {
            throw ZitadelAuthError.config("secrets")
        }
        if options.store == nil { auth.services.warn(ZitadelAuthError.config("store")) }
        store = options.store ?? ZitadelMemoryTokenStore(clock: auth.services.clock)
        let config = auth.config
        registrations =
            try options.registrations ?? [
                ZitadelFixedRegistration(
                    issuer: config.issuer, clientId: config.clientId ?? ZitadelClientId(""),
                    credential: auth.credential)
            ]
        sealer = try ZitadelSealer(
            config.secrets ?? [ZitadelSecret(Base64URL.encode(ZitadelSystemRandom().bytes(32)))])
        guarded = GuardedClient(transport: auth.services.http, allowedPrivate: auth.options.allowedPrivateHosts)
        var services = auth.services
        services.http = guarded
        self.services = services
    }

    /// Connects for a user. Throws `loginRequired` with the address to open.
    public func connect(_ server: ZitadelResourceUrl, owner: String) async throws -> any ZitadelHttpClient {
        guard !owner.isEmpty else { throw ZitadelAuthError.config("owner") }
        _ = try address(server.value)
        if try await grant(server.value, owner) == nil {
            let challenge = try await probe(server.value)
            try await login(server.value, owner, challenge, scopes: nil, stepUps: nil)
        }
        return ZitadelClosureHttpClient { request in try await self.call(server.value, owner, request) }
    }

    /// Connects for the application itself, with the client credentials grant.
    public func connectService(_ server: ZitadelResourceUrl) async throws -> any ZitadelHttpClient {
        let address = try address(server.value)
        _ = try await resource(server.value, try await probe(server.value))
        let held = ServiceToken()
        return ZitadelClosureHttpClient { request in
            let target = try self.covered(address, request)
            func token(_ rejected: String?) async throws -> String {
                let now = self.services.clock.now().timeIntervalSince1970
                if let found = await held.value, found.token != rejected, found.until > now + 30 { return found.token }
                let found = try await self.resource(server.value, nil)
                let (_, tokens) = try await self.tokenClient(found.issuer, server.value)
                let scopes = try self.fromServer([found.scopes]).map(ZitadelScope.init) + self.options.scopes
                let set = try await tokens.request(ZitadelServiceGrant(scopes: scopes, resources: [server]))
                await held.set(set.accessToken.reveal(), set.expiresAt?.timeIntervalSince1970 ?? 0)
                return set.accessToken.reveal()
            }
            func send(_ access: String) async throws -> ZitadelHttpResponse {
                var copy = request
                copy.headers.set("authorization", "Bearer \(access)")
                _ = target
                return try await self.guarded.send(copy)
            }
            let first = try await token(nil)
            var response = try await send(first)
            let error = ZitadelChallenge.parse(response.headers.values("www-authenticate"))?.error
            if response.status == 401, error == "invalid_token" {
                response = try await send(try await token(first))
            } else if error == "insufficient_scope" || error == "insufficient_user_authentication" {
                throw ZitadelAuthError(.permissionMissing)
            }
            return response
        }
    }

    private func address(_ server: String) throws -> ZitadelURL {
        guard let address = ZitadelURL(server), address.fragment == nil,
            address.scheme == "https" || auth.options.allowedPrivateHosts.contains(address.host)
        else { throw ZitadelAuthError.config("server") }
        return address
    }

    // A token goes only to the server it was issued for.
    private func covered(_ base: ZitadelURL, _ request: ZitadelHttpRequest) throws -> String {
        guard let target = request.address, target.userInfo == nil, target.origin == base.origin else {
            throw ZitadelAuthError.config("url")
        }
        let path = target.path
        let lower = path.lowercased()
        var prefix = base.path
        if prefix.hasSuffix("/") { prefix.removeLast() }
        let segments = lower.replacingOccurrences(of: "%2e", with: ".").split(separator: "/")
        guard !lower.contains("%2f"), !lower.contains("%5c"), !segments.contains("."), !segments.contains(".."),
            path == base.path || path.hasPrefix("\(prefix)/")
        else { throw ZitadelAuthError.config("url") }
        return base.origin
    }

    /// Finishes the login of `connect` and returns the server.
    public func finish(_ request: ZitadelHttpRequest, owner: String) async throws -> ZitadelResourceUrl {
        let invalid = ZitadelAuthError(.callbackInvalid)
        let params = request.address?.queryItems ?? []
        guard let state = params.first(where: { $0.0 == "state" })?.1, !state.isEmpty else { throw invalid }
        guard var attempt = open(try await store.take(key("attempt", state))), let verifier = attempt.verifier,
            attempt.owner == owner
        else { throw invalid }
        let metadata = try await discover(attempt.issuer).metadata
        let answer = ZitadelAuthorizeAnswer(
            params: params, state: state, verifier: verifier, issuer: attempt.issuer,
            issuerRequired: metadata.authorizationResponseIssParameterSupported)
        _ = try await ZitadelStateStep().accept(answer)
        _ = try await ZitadelIssuerStep().accept(answer)
        if params.contains(where: { $0.0 == "error" }) { throw ZitadelAuthError(.loginRefused) }
        guard let code = params.first(where: { $0.0 == "code" })?.1, !code.isEmpty else { throw invalid }
        let server = try ZitadelResourceUrl(attempt.server)
        let (clientId, client) = try await tokenClient(attempt.issuer, server.value)
        guard clientId == attempt.clientId else { throw invalid }
        let set = try await client.request(
            ZitadelCodeGrant(code: code, verifier: verifier, redirectURL: redirectURL, resources: [server]))
        attempt.verifier = nil
        let record = attempt
        try await locked(server.value, owner) { _ = try await self.save(record, set) }
        return server
    }

    private func json(_ url: String) async throws -> ZitadelJSON? {
        var headers = ZitadelHeaders()
        headers.set("accept", "application/json")
        let response: ZitadelHttpResponse
        do {
            response = try await guarded.send(
                ZitadelHttpRequest(method: "GET", url: url, headers: headers, timeout: services.timeout))
        } catch let error as ZitadelAuthError {
            throw error
        } catch {
            throw ZitadelAuthError(.serverUnavailable, cause: error)
        }
        guard response.ok else { return nil }
        guard response.body.count <= 1024 * 1024 else { throw ZitadelAuthError(.serverRefused) }
        return try? ZitadelJSON.parse(response.body)
    }

    private func discover(_ issuer: String) async throws -> (metadata: ZitadelServerMetadata, scopes: [String]) {
        guard let url = ZitadelURL(issuer) else { throw ZitadelAuthError(.serverRefused) }
        var path = url.path
        if path.hasSuffix("/") { path.removeLast() }
        var urls = ["oauth-authorization-server", "openid-configuration"].map {
            "\(url.origin)/.well-known/\($0)\(path)"
        }
        if !path.isEmpty { urls.append("\(url.origin)\(path)/.well-known/openid-configuration") }
        for one in urls {
            guard let document = try await json(one) else { continue }
            guard document["code_challenge_methods_supported"]?.strings?.contains("S256") == true else { break }
            return (
                try ZitadelServerMetadata.parse(document, issuer: issuer),
                document["scopes_supported"]?.strings ?? []
            )
        }
        throw ZitadelAuthError(.serverRefused)
    }

    func usesAppClient(_ server: String) -> Bool {
        appClientServers.contains(ZitadelURL(server)?.origin.lowercased() ?? "")
    }

    // The own client is only for a server that the developer listed.
    private func registered(_ metadata: ZitadelServerMetadata, _ server: String) async throws
        -> ZitadelRegisteredClient
    {
        let applies = options.registrations != nil || usesAppClient(server)
        for registration in applies ? registrations : [] {
            if let found = try await registration.client(metadata) { return found }
        }
        throw ZitadelAuthError(.serverRefused)
    }

    private func tokenClient(_ issuer: String, _ server: String) async throws -> (String, ZitadelTokenClient) {
        let metadata = try await discover(issuer).metadata
        let client = try await registered(metadata, server)
        return (
            client.clientId.value,
            ZitadelTokenClient(
                metadata: { metadata }, credential: client.credential, services: services, clientId: client.clientId)
        )
    }

    private func probe(_ server: String) async throws -> ZitadelChallenge? {
        do {
            let response = try await guarded.send(
                ZitadelHttpRequest(method: "GET", url: server, timeout: services.timeout))
            return ZitadelChallenge.parse(response.headers.values("www-authenticate"))
        } catch let error as ZitadelAuthError {
            throw error
        } catch {
            throw ZitadelAuthError(.serverUnavailable, cause: error)
        }
    }

    private func resource(_ server: String, _ challenge: ZitadelChallenge?) async throws
        -> (issuer: String, scopes: [String])
    {
        guard let url = ZitadelURL(server) else { throw ZitadelAuthError.config("server") }
        let known = "\(url.origin)/.well-known/oauth-protected-resource"
        let lookups =
            challenge?.resourceMetadata.map { [($0, server)] }
            ?? [("\(known)\(url.path == "/" ? "" : url.path)", server), (known, url.origin)]
        func plain(_ text: String) -> String {
            guard let found = ZitadelURL(text) else { return text }
            var out = found.description
            if found.path == "/", out.hasSuffix("/") { out.removeLast() }
            return out
        }
        for (address, expected) in lookups {
            guard let document = try await json(address) else { continue }
            guard let found = document["resource"]?.string, plain(found) == plain(expected) else { break }
            let allowed = options.allowedIssuers?.map(\.value)
            guard
                let issuer = document["authorization_servers"]?.strings?.first(where: {
                    allowed?.contains($0) ?? true
                })
            else { throw ZitadelAuthError(.issuerNotAllowed) }
            return (issuer, document["scopes_supported"]?.strings ?? [])
        }
        throw ZitadelAuthError(.serverRefused)
    }

    // A server must not ask for the reserved scopes of ZITADEL.
    private func fromServer(_ lists: [[String]?]) -> [String] {
        let accepted = options.serverScopes?.map(\.value)
        return lists.flatMap { $0 ?? [] }.flatMap { $0.split(whereSeparator: \.isWhitespace).map(String.init) }
            .filter { scope in
                accepted?.contains(scope)
                    ?? !reservedScopes.contains { scope.lowercased().hasPrefix($0) }
            }
    }

    private func login(
        _ server: String, _ owner: String, _ challenge: ZitadelChallenge?, scopes earlier: [String]?, stepUps: Int?
    ) async throws -> Never {
        let found = try await resource(server, challenge)
        let discovered = try await discover(found.issuer)
        guard let endpoint = discovered.metadata.authorizationEndpoint.flatMap(ZitadelURL.init) else {
            throw ZitadelAuthError(.serverRefused)
        }
        let clientId = try await registered(discovered.metadata, server).clientId.value
        var scopes: [String] = []
        for scope in fromServer([earlier, challenge?.scope ?? found.scopes]) + options.scopes.map(\.value)
            + (discovered.scopes.contains("offline_access") ? ["offline_access"] : [])
        where !scopes.contains(scope) {
            scopes.append(scope)
        }
        var request = try await ZitadelStateStep(services.random).prepare(ZitadelAuthorizeRequest())
        request = try await ZitadelPkceStep(services.random).prepare(request)
        let state = request.state ?? randomValue(services.random)
        let attempt = Stored(
            owner: owner, server: server, issuer: found.issuer, clientId: clientId, scopes: scopes,
            verifier: request.verifier, stepUps: stepUps)
        try await keep(owner, key("attempt", state), attempt, lifeSeconds: attemptSeconds)
        request.params.removeAll { $0.0 == "nonce" }
        request.set("response_type", "code")
        request.set("client_id", clientId)
        request.set("redirect_uri", redirectURL)
        request.set("resource", server)
        if !scopes.isEmpty { request.set("scope", scopes.joined(separator: " ")) }
        if let acr = challenge?.acrValues { request.set("acr_values", acr.joined(separator: " ")) }
        if let age = challenge?.maxAgeSeconds { request.set("max_age", String(age)) }
        throw ZitadelAuthError(.loginRequired, loginURL: endpoint.addingQuery(request.params).description)
    }

    private func call(_ server: String, _ owner: String, _ request: ZitadelHttpRequest) async throws
        -> ZitadelHttpResponse
    {
        guard let base = ZitadelURL(server) else { throw ZitadelAuthError.config("server") }
        _ = try covered(base, request)
        func send(_ grant: Stored) async throws -> ZitadelHttpResponse {
            var copy = request
            copy.headers.set("authorization", "Bearer \(grant.access ?? "")")
            return try await guarded.send(copy)
        }
        guard var grant = try await grant(server, owner) else {
            try await login(server, owner, nil, scopes: nil, stepUps: nil)
        }
        let soon = Int(services.clock.now().timeIntervalSince1970) + 30
        if let expires = grant.expires, expires <= soon { grant = try await renew(server, owner, grant) }
        var response = try await send(grant)
        let challenge = ZitadelChallenge.parse(response.headers.values("www-authenticate"))
        if response.status == 401, challenge?.error == "invalid_token" {
            grant = try await renew(server, owner, grant)
            response = try await send(grant)
        } else if response.status == 403, challenge?.error == "insufficient_scope" {
            let stepUps = (grant.stepUps ?? 0) + 1
            if stepUps > options.maxStepUps { throw ZitadelAuthError(.permissionMissing) }
            try await count(server, owner, stepUps)
            try await login(server, owner, challenge, scopes: grant.scopes, stepUps: stepUps)
        } else if response.status == 401, challenge?.error == "insufficient_user_authentication" {
            try await login(server, owner, challenge, scopes: grant.scopes, stepUps: grant.stepUps)
        } else if response.ok, (grant.stepUps ?? 0) > 0 {
            try await count(server, owner, nil)
        }
        return response
    }

    private func locked<T: Sendable>(
        _ server: String, _ owner: String, _ work: @escaping @Sendable () async throws -> T
    ) async throws -> T {
        let seconds = services.timeout.rounded(.up) * 2
        return try await services.locker.withLock(
            key("token", owner, canonical(server)), leaseSeconds: seconds, waitSeconds: seconds, work)
    }

    private func count(_ server: String, _ owner: String, _ stepUps: Int?) async throws {
        try await locked(server, owner) {
            if var current = try await self.grant(server, owner) {
                current.stepUps = stepUps
                try await self.put(current)
            }
        }
    }

    private func renew(_ server: String, _ owner: String, _ old: Stored) async throws -> Stored {
        let renewed = try await locked(server, owner) { () async throws -> Stored? in
            let current = try await self.grant(server, owner)
            guard let current, current.access == old.access else { return current }
            guard let refresh = current.refresh else { return nil }
            do {
                let (clientId, client) = try await self.tokenClient(current.issuer, server)
                guard clientId == current.clientId else { return nil }
                let next = try await client.request(
                    ZitadelRefreshGrant(
                        try ZitadelRefreshToken(refresh), resources: [try ZitadelResourceUrl(server)]))
                return try await self.save(current, next)
            } catch let error as ZitadelAuthError where error.code == .serverRefused && error.serverError != nil {
                return nil
            }
        }
        if let renewed { return renewed }
        try await login(server, owner, nil, scopes: old.scopes, stepUps: nil)
    }

    private func key(_ parts: String...) -> String {
        "zitadel:mcp:" + sha256(Data(parts.joined(separator: "\0").utf8)).map { String(format: "%02x", $0) }.joined()
    }

    private func seal(_ value: Stored) throws -> String { try sealer.seal("mcp-client", value.json.text()) }

    private func open(_ sealed: String?) -> Stored? {
        sealed.flatMap { sealer.open("mcp-client", $0) }.flatMap { try? ZitadelJSON.parse($0) }.flatMap(Stored.init)
    }

    private func grant(_ server: String, _ owner: String) async throws -> Stored? {
        let found = open(try await store.get(key("token", owner, canonical(server))))
        return found?.access == nil ? nil : found
    }

    private func put(_ grant: Stored) async throws {
        try await keep(
            grant.owner, key("token", grant.owner, canonical(grant.server)), grant, lifeSeconds: recordSeconds)
    }

    private func keep(_ owner: String, _ name: String, _ record: Stored, lifeSeconds: Int) async throws {
        if let memory = store as? ZitadelMemoryTokenStore {
            await memory.put(owner: owner, name, try seal(record), lifeSeconds: lifeSeconds)
            return
        }
        try await store.put(name, try seal(record), lifeSeconds: lifeSeconds)
    }

    private func save(_ record: Stored, _ tokens: ZitadelTokenSet) async throws -> Stored {
        var grant = record
        grant.access = tokens.accessToken.reveal()
        grant.refresh = tokens.refreshToken?.reveal() ?? record.refresh
        grant.expires = Int(
            tokens.expiresAt?.timeIntervalSince1970 ?? services.clock.now().timeIntervalSince1970 + 3600)
        try await put(grant)
        return grant
    }
}

private actor ServiceToken {
    var value: (token: String, until: Double)?
    func set(_ token: String, _ until: Double) { value = (token, until) }
}
