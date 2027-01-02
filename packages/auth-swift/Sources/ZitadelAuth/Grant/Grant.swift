import Foundation

/// The parameters of one token request.
public protocol ZitadelGrant: Sendable {
    func parameters() async throws -> [(String, String)]
}

private func parameterList(
    _ values: [(String, String?)], scopes: [ZitadelScope] = [], resources: [ZitadelResourceUrl] = []
) -> [(String, String)] {
    var out = values.compactMap { name, value in value.map { (name, $0) } }
    if !scopes.isEmpty {
        var seen = Set<String>()
        out.append(("scope", scopes.map(\.value).filter { seen.insert($0).inserted }.joined(separator: " ")))
    }
    for resource in resources { out.append(("resource", resource.value)) }
    return out
}

public struct ZitadelCodeGrant: ZitadelGrant {
    private let code: String
    private let verifier: String
    private let redirectURL: String
    private let resources: [ZitadelResourceUrl]

    public init(code: String, verifier: String, redirectURL: String, resources: [ZitadelResourceUrl] = []) {
        self.code = code
        self.verifier = verifier
        self.redirectURL = redirectURL
        self.resources = resources
    }

    public func parameters() async throws -> [(String, String)] {
        parameterList(
            [
                ("grant_type", "authorization_code"), ("code", code), ("code_verifier", verifier),
                ("redirect_uri", redirectURL),
            ], resources: resources)
    }
}

public struct ZitadelRefreshGrant: ZitadelGrant {
    private let token: ZitadelRefreshToken
    private let scopes: [ZitadelScope]
    private let resources: [ZitadelResourceUrl]

    public init(_ token: ZitadelRefreshToken, scopes: [ZitadelScope] = [], resources: [ZitadelResourceUrl] = []) {
        self.token = token
        self.scopes = scopes
        self.resources = resources
    }

    public func parameters() async throws -> [(String, String)] {
        parameterList(
            [("grant_type", "refresh_token"), ("refresh_token", token.reveal())], scopes: scopes, resources: resources)
    }
}

public struct ZitadelServiceGrant: ZitadelGrant {
    private let scopes: [ZitadelScope]
    private let resources: [ZitadelResourceUrl]

    public init(scopes: [ZitadelScope] = [], resources: [ZitadelResourceUrl] = []) {
        self.scopes = scopes
        self.resources = resources
    }

    public func parameters() async throws -> [(String, String)] {
        parameterList([("grant_type", "client_credentials")], scopes: scopes, resources: resources)
    }
}

/// The JWT bearer grant of a service account.
public struct ZitadelAssertionGrant: ZitadelGrant {
    private let signer: any ZitadelSigner
    private let subject: String
    private let audience: String
    private let scopes: [ZitadelScope]
    private let clock: any ZitadelClock

    public init(
        signer: any ZitadelSigner, subject: String, audience: String, scopes: [ZitadelScope] = [],
        clock: any ZitadelClock = ZitadelSystemClock()
    ) {
        self.signer = signer
        self.subject = subject
        self.audience = audience
        self.scopes = scopes
        self.clock = clock
    }

    public func parameters() async throws -> [(String, String)] {
        guard !subject.isEmpty else { throw ZitadelAuthError.config("assertion") }
        let now = Int(clock.now().timeIntervalSince1970.rounded(.down))
        let assertion = try await ZitadelJwt().sign(
            [
                "iss": .string(subject), "sub": .string(subject), "aud": .string(audience), "iat": ZitadelJSON(now),
                "exp": ZitadelJSON(now + 60), "jti": .string(UUID().uuidString.lowercased()),
            ], signer: signer)
        return parameterList(
            [("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer"), ("assertion", assertion)], scopes: scopes)
    }
}

// The largest lifetime in seconds, about 31 years. Another value is not read, so that
// a time from it always fits an integer.
private let maxSeconds = 1e9

private func lifetime(_ value: ZitadelJSON?) -> Double? {
    guard let found = value?.number ?? value?.string.flatMap(Double.init), found.isFinite, abs(found) <= maxSeconds
    else { return nil }
    return found
}

/// The tokens of one answer of the token endpoint.
public struct ZitadelTokenSet: Sendable {
    public var accessToken: ZitadelAccessToken
    public var expiresAt: Date?
    public var refreshToken: ZitadelRefreshToken?
    public var idToken: ZitadelIdToken?
    public var scopes: [ZitadelScope]

    public init(
        accessToken: ZitadelAccessToken, expiresAt: Date? = nil, refreshToken: ZitadelRefreshToken? = nil,
        idToken: ZitadelIdToken? = nil, scopes: [ZitadelScope] = []
    ) {
        self.accessToken = accessToken
        self.expiresAt = expiresAt
        self.refreshToken = refreshToken
        self.idToken = idToken
        self.scopes = scopes
    }

    /// The plain form that a sealed value holds, the same in every library.
    var wire: ZitadelJSONObject {
        var out = ZitadelJSONObject([("access_token", .string(accessToken.reveal()))])
        if let expiresAt { out["expires_at"] = ZitadelJSON(Int(expiresAt.timeIntervalSince1970.rounded(.down))) }
        if let refreshToken { out["refresh_token"] = .string(refreshToken.reveal()) }
        if let idToken { out["id_token"] = .string(idToken.reveal()) }
        if !scopes.isEmpty { out["scopes"] = ZitadelJSON(scopes.map(\.value)) }
        return out
    }

    init(wire: ZitadelJSONObject) throws {
        func text(_ name: String) -> String? { wire[name]?.string.flatMap { $0.isEmpty ? nil : $0 } }
        let expires = wire["expires_at"]?.number ?? 0
        self.init(
            accessToken: try ZitadelAccessToken(text("access_token") ?? ""),
            expiresAt: expires != 0 ? Date(timeIntervalSince1970: expires) : nil,
            refreshToken: try text("refresh_token").map { try ZitadelRefreshToken($0) },
            idToken: try text("id_token").map { try ZitadelIdToken($0) },
            scopes: try (wire["scopes"]?.strings ?? []).map(ZitadelScope.init))
    }
}

/// The nonces that the server gave for DPoP, per endpoint.
private actor Nonces {
    private var values: [String: String] = [:]
    func get(_ url: String) -> String? { values[url] }
    func set(_ url: String, _ value: String) { values[url] = value }
}

/// Calls the token, introspection and revocation endpoints.
public struct ZitadelTokenClient: Sendable {
    public typealias Metadata = @Sendable () async throws -> ZitadelServerMetadata

    private let metadata: Metadata
    private var credential: any ZitadelCredential
    public let services: ZitadelServices
    private let clientId: ZitadelClientId?
    private var dpop: ZitadelDPoPSender?
    private var nonces = Nonces()

    public init(
        metadata: @escaping Metadata, credential: any ZitadelCredential, services: ZitadelServices,
        clientId: ZitadelClientId? = nil
    ) {
        self.metadata = metadata
        self.credential = credential
        self.services = services
        self.clientId = clientId
    }

    public func withCredential(_ credential: any ZitadelCredential) -> ZitadelTokenClient {
        var other = self
        other.credential = credential
        return other
    }

    public func withDpop(_ sender: ZitadelDPoPSender) -> ZitadelTokenClient {
        var other = self
        other.dpop = sender
        other.nonces = Nonces()
        return other
    }

    public func request(_ grant: any ZitadelGrant) async throws -> ZitadelTokenSet {
        let metadata = try await metadata()
        let started = services.clock.now()
        let parameters = try await grant.parameters()
        services.observe(
            "token.request", ["grant_type": parameters.first { $0.0 == "grant_type" }?.1 ?? ""])
        let body = try await token(metadata, grant, parameters)
        let wanted = dpop == nil ? "bearer" : "dpop"
        guard let access = body["access_token"]?.string, !access.isEmpty,
            body["token_type"]?.string?.lowercased() == wanted
        else {
            // A bearer token is never used in the place of a bound one.
            if dpop != nil { throw ZitadelAuthError(.proofInvalid, standard: "RFC 9449") }
            throw ZitadelAuthError(.tokenInvalid)
        }
        func text(_ name: String) -> String? { body[name]?.string.flatMap { $0.isEmpty ? nil : $0 } }
        let seconds = lifetime(body["expires_in"])
        return ZitadelTokenSet(
            accessToken: try ZitadelAccessToken(access),
            expiresAt: seconds.map { started.addingTimeInterval($0) },
            refreshToken: try text("refresh_token").map { try ZitadelRefreshToken($0) },
            idToken: try text("id_token").map { try ZitadelIdToken($0) },
            scopes: try (body["scope"]?.string ?? "").split(separator: " ").map { try ZitadelScope(String($0)) })
    }

    private func token(
        _ metadata: ZitadelServerMetadata, _ grant: any ZitadelGrant, _ parameters: [(String, String)]
    ) async throws -> ZitadelJSONObject {
        // A server without DPoP would give a bearer token.
        if let dpop, metadata.dpopSigningAlgValuesSupported?.contains(dpop.algorithm) != true {
            throw ZitadelAuthError(.serverRefused, standard: "RFC 9449")
        }
        return try await send(metadata.tokenEndpoint, parameters) { try await grant.parameters() }
    }

    public func introspect(_ token: ZitadelAccessToken) async throws -> ZitadelJSONObject {
        guard let url = try await metadata().introspectionEndpoint else { throw ZitadelAuthError(.serverRefused) }
        return try await send(url, [("token", token.reveal())])
    }

    public func revoke(_ token: ZitadelSecret) async throws {
        guard let url = try await metadata().revocationEndpoint else { throw ZitadelAuthError(.serverRefused) }
        let hint = token is ZitadelRefreshToken ? "refresh_token" : "access_token"
        _ = try await send(url, [("token", token.reveal()), ("token_type_hint", hint)], empty: true)
    }

    private func send(
        _ url: String, _ body: [(String, String)], empty: Bool = false,
        again: (() async throws -> [(String, String)])? = nil
    ) async throws -> ZitadelJSONObject {
        let before = await nonces.get(url)
        do {
            return try await attempt(url, body, empty: empty)
        } catch let error as ZitadelAuthError {
            let after = await nonces.get(url)
            guard error.serverError == "use_dpop_nonce", after != before else { throw error }
            return try await attempt(url, try await again?() ?? body, empty: empty)
        }
    }

    private func attempt(_ url: String, _ body: [(String, String)], empty: Bool) async throws -> ZitadelJSONObject {
        let initial = ZitadelTokenRequest(
            url: url,
            headers: ["accept": "application/json", "content-type": "application/x-www-form-urlencoded"],
            body: body, issuer: try await metadata().issuer, clientId: clientId)
        let request = try await credential.authenticate(initial)
        var headers = request.headers
        if let dpop {
            let proven = try await dpop.prove(
                ZitadelHttpRequest(method: "POST", url: request.url), token: nil, nonce: await nonces.get(url))
            headers.set("dpop", proven.headers["dpop"] ?? "")
        }
        let response: ZitadelHttpResponse
        do {
            response = try await services.send(
                ZitadelHttpRequest(
                    method: "POST", url: request.url, headers: headers,
                    body: Data(ZitadelForm.encode(request.body).utf8)))
            guard response.body.count <= 1_048_576 else { throw ZitadelReason("the answer is too large") }
        } catch {
            try Task.checkCancellation()
            throw ZitadelAuthError(.serverUnavailable, cause: error)
        }
        if dpop != nil, let nonce = response.headers["dpop-nonce"], !nonce.isEmpty { await nonces.set(url, nonce) }
        let parsed = (try? ZitadelJSON.parse(response.body))?.object
        if response.ok, parsed != nil || empty { return parsed ?? ZitadelJSONObject() }
        let down = response.status >= 500 || response.status == 429 || response.ok
        var failure = ZitadelAuthError(
            down ? .serverUnavailable : .serverRefused, serverError: parsed?["error"]?.string,
            serverDescription: parsed?["error_description"]?.string)
        if parsed?["error"]?.string == "consent_required" {
            failure.consentURL = parsed?["consent_url"]?.string
            failure.consentCause = parsed?["cause"]?.string
        }
        throw failure
    }
}

public struct ZitadelRevocation: Sendable {
    private let client: ZitadelTokenClient
    public init(_ client: ZitadelTokenClient) { self.client = client }
    public func revoke(_ token: ZitadelSecret) async throws { try await client.revoke(token) }
}

private let noTime = "0001-01-01T00:00:00Z"

private func rfc3339(_ date: Date) -> String {
    date.formatted(Date.ISO8601FormatStyle(includingFractionalSeconds: true))
}

func parseRFC3339(_ text: String) -> Date? {
    var value = text
    // Other libraries write up to nine digits of a second; three are enough here.
    if let dot = value.firstIndex(of: ".") {
        let start = value.index(after: dot)
        let end = value[start...].firstIndex { !$0.isNumber } ?? value.endIndex
        let digits = String((String(value[start..<end]) + "000").prefix(3))
        value.replaceSubrange(start..<end, with: digits)
        return try? Date.ISO8601FormatStyle(includingFractionalSeconds: true).parse(value)
    }
    return try? Date.ISO8601FormatStyle().parse(value)
}

/// Renews a token set. Refresh tokens work one time, so parallel callers share one renewal,
/// also across the instances that share the cache and the locker.
public actor ZitadelTokenRenewer {
    private let client: ZitadelTokenClient
    private let sealer: ZitadelSealer
    private let services: ZitadelServices
    private var running: [String: Task<ZitadelTokenSet, any Error>] = [:]

    public init(client: ZitadelTokenClient, sealer: ZitadelSealer, services: ZitadelServices) {
        self.client = client
        self.sealer = sealer
        self.services = services
    }

    public func renew(_ set: ZitadelTokenSet, resource: ZitadelResourceUrl? = nil) async throws -> ZitadelTokenSet {
        guard let refresh = set.refreshToken else { throw ZitadelAuthError(.renewalRefused) }
        try Task.checkCancellation()
        let key = "zitadel:renewal:\(sha256URL(refresh.reveal()))"
        let job = "\(key) \(resource?.value ?? "")"
        let work: Task<ZitadelTokenSet, any Error>
        if let found = running[job] {
            work = found
        } else {
            // Not the task of the caller: a caller that leaves must not lose the new token.
            work = Task {
                defer { self.done(job) }
                return try await self.run(key, set, refresh, resource)
            }
            running[job] = work
        }
        return try await work.value
    }

    private func done(_ job: String) { running[job] = nil }

    private func run(
        _ key: String, _ old: ZitadelTokenSet, _ refresh: ZitadelRefreshToken, _ resource: ZitadelResourceUrl?
    ) async throws -> ZitadelTokenSet {
        let seconds = services.timeout.rounded(.up)
        let slot = resource?.value ?? ""
        return try await services.locker.withLock(key, leaseSeconds: seconds * 2, waitSeconds: seconds * 2) {
            let cached = await self.cached(key)
            if let found = cached?.sets[slot] { return found }
            // Another resource has used the token already, so its successor is next.
            let current = cached?.latest ?? refresh
            var next: ZitadelTokenSet
            do {
                next = try await self.client.request(
                    ZitadelRefreshGrant(current, resources: resource.map { [$0] } ?? []))
            } catch let error as ZitadelAuthError
                where error.code == .serverRefused
                && (error.serverError == "invalid_grant" || error.serverError == "invalid_request")
            {
                // Another server can have used the token at the same moment.
                if let other = await self.cached(key)?.sets[slot] { return other }
                throw ZitadelAuthError(.renewalRefused, cause: error)
            }
            next.refreshToken = next.refreshToken ?? current
            next.idToken = next.idToken ?? old.idToken
            if next.scopes.isEmpty { next.scopes = old.scopes }
            // The refresh token is spent, so a failing cache must not lose the new one.
            var sets = cached?.sets ?? [:]
            sets[slot] = next
            try? await self.remember(key, sets, next.refreshToken!)
            if current.reveal() != refresh.reveal() {
                // Also under the token that was spent now, for a session that holds it.
                try? await self.remember("zitadel:renewal:\(sha256URL(current.reveal()))", sets, next.refreshToken!)
            }
            return next
        }
    }

    private func remember(_ key: String, _ sets: [String: ZitadelTokenSet], _ latest: ZitadelRefreshToken)
        async throws
    {
        var slots = ZitadelJSONObject()
        for (slot, set) in sets.sorted(by: { $0.key < $1.key }) {
            slots[slot] = [
                "AccessToken": .string(set.accessToken.reveal()),
                "ExpiresAt": .string(set.expiresAt.map(rfc3339) ?? noTime),
                "IDToken": .string(set.idToken?.reveal() ?? ""),
                "Scopes": set.scopes.isEmpty ? .null : ZitadelJSON(set.scopes.map(\.value)),
            ]
        }
        let renewal: ZitadelJSON = ["RefreshToken": .string(latest.reveal()), "Sets": .object(slots)]
        try await services.cache.put(key, try sealer.seal("renewal", renewal.text()), lifeSeconds: 60)
    }

    private func cached(_ key: String) async -> (sets: [String: ZitadelTokenSet], latest: ZitadelRefreshToken?)? {
        guard let sealed = (try? await services.cache.get(key)) ?? nil, let plain = sealer.open("renewal", sealed),
            let renewal = try? ZitadelJSON.parse(plain)
        else { return nil }
        let latest = renewal["RefreshToken"]?.string.flatMap { try? ZitadelRefreshToken($0) }
        var sets: [String: ZitadelTokenSet] = [:]
        for (slot, set) in renewal["Sets"]?.object ?? ZitadelJSONObject() {
            guard let access = set["AccessToken"]?.string.flatMap({ try? ZitadelAccessToken($0) }) else { continue }
            let expires = set["ExpiresAt"]?.string ?? noTime
            sets[slot] = ZitadelTokenSet(
                accessToken: access, expiresAt: expires.hasPrefix("0001-") ? nil : parseRFC3339(expires),
                refreshToken: latest,
                idToken: set["IDToken"]?.string.flatMap { try? ZitadelIdToken($0) },
                scopes: (set["Scopes"]?.strings ?? []).compactMap { try? ZitadelScope($0) })
        }
        return (sets, latest)
    }
}
