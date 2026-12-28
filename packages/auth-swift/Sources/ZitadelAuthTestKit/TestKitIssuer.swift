import Foundation
import ZitadelAuth

public struct ZitadelFakeRequest: Sendable {
    public let url: ZitadelURL
    public let headers: ZitadelHeaders
    public let body: [(String, String)]
    public func value(_ name: String) -> String? { body.first { $0.0 == name }?.1 }
}

/// A ZITADEL in memory, for tests. It is its own `ZitadelHttpClient`.
public final class ZitadelFakeIssuer: ZitadelHttpClient, @unchecked Sendable {
    public let issuer = "https://issuer.example.com"
    public let clientId = "client-1"
    public let clock: ZitadelFixedClock
    private let signer: any ZitadelSigner
    private let lock = NSLock()
    private var state = State()

    private struct State {
        var requests: [ZitadelFakeRequest] = []
        var claims: ZitadelJSONObject = ZitadelJSONObject([
            ("sub", "user-1"), ("auth_time", ZitadelJSON(1_767_225_600)), ("sid", "server-session-1"),
        ])
        var nonce: String?
        var answers: [String: @Sendable () -> ZitadelHttpResponse] = [:]
        var codes: [String: String] = [:]
        var revoked: [String] = []
        var count = 0
    }

    private func locked<T>(_ work: (inout State) -> T) -> T {
        lock.lock()
        defer { lock.unlock() }
        return work(&state)
    }

    public init(signer: (any ZitadelSigner)? = nil, clock: ZitadelFixedClock = ZitadelFixedClock()) {
        self.signer = signer ?? zitadelFakeSigner()
        self.clock = clock
    }

    public var requests: [ZitadelFakeRequest] { locked { $0.requests } }
    public var revoked: [String] { locked { $0.revoked } }
    public var claims: ZitadelJSONObject {
        get { locked { $0.claims } }
        set { locked { $0.claims = newValue } }
    }
    public var nonce: String? {
        get { locked { $0.nonce } }
        set { locked { $0.nonce = newValue } }
    }

    /// Replaces the answer of one path.
    public func answer(_ path: String, _ response: (@Sendable () -> ZitadelHttpResponse)?) {
        locked { $0.answers[path] = response }
    }

    public func config() throws -> ZitadelAuthConfig {
        ZitadelAuthConfig(
            issuer: try ZitadelIssuer(issuer), clientId: try ZitadelClientId(clientId),
            redirectURL: "https://app.example.com/auth/callback",
            secrets: [try ZitadelSecret(zitadelTestSecret)],
            lifetime: ZitadelLifetime(idleSeconds: 3600, maxSeconds: 86_400))
    }

    /// Services whose HTTP client and clock are this issuer.
    public var services: ZitadelServices { ZitadelServices(http: self, clock: clock) }

    public func publicKey() throws -> ZitadelPublicKey { try signer.publicKey() }

    public func logIn(_ user: ZitadelFakeUser) { claims = user.claims() }

    /// A signed token. A claim set to `.null` is left out.
    public func token(_ extra: ZitadelJSONObject = ZitadelJSONObject(), type: String = "at+jwt") async throws -> String
    {
        let now = Int(clock.now().timeIntervalSince1970)
        var all = ZitadelJSONObject([
            ("iss", .string(issuer)), ("aud", .array([.string(clientId)])), ("iat", ZitadelJSON(now)),
            ("exp", ZitadelJSON(now + 300)),
        ])
        for (name, value) in claims { all[name] = value }
        for (name, value) in extra { all[name] = value }
        var kept = ZitadelJSONObject()
        for (name, value) in all where value != .null { kept[name] = value }
        return try await ZitadelJwt(clock: clock).sign(
            .object(kept), signer: signer, header: ZitadelJSONObject([("typ", .string(type))]))
    }

    public func token(_ user: ZitadelFakeUser, audience: String) async throws -> String {
        var claims = user.claims()
        claims["aud"] = .array([.string(audience)])
        return try await token(claims)
    }

    public func serviceToken(clientId: String, audience: String) async throws -> String {
        try await token(
            ZitadelJSONObject([
                ("sub", .string(clientId)), ("client_id", .string(clientId)), ("aud", .array([.string(audience)])),
                ("jti", .string(UUID().uuidString)), ("auth_time", .null), ("sid", .null),
            ]))
    }

    public func logoutToken(userId: String? = nil, sessionId: String? = nil) async throws -> String {
        try await token(
            ZitadelJSONObject([
                ("sub", userId.map { .string($0) } ?? .null), ("sid", sessionId.map { .string($0) } ?? .null),
                ("jti", .string(UUID().uuidString)), ("auth_time", .null),
                ("events", ["http://schemas.openid.net/event/backchannel-logout": .object(ZitadelJSONObject())]),
            ]), type: "logout+jwt")
    }

    private func json(_ value: ZitadelJSON, status: Int = 200) -> ZitadelHttpResponse {
        var headers = ZitadelHeaders()
        headers.set("content-type", "application/json")
        return ZitadelHttpResponse(status: status, headers: headers, body: Data(value.text().utf8))
    }

    public func send(_ request: ZitadelHttpRequest) async throws -> ZitadelHttpResponse {
        guard let url = request.address else { return ZitadelHttpResponse(status: 404) }
        let text = request.method == "POST" ? String(decoding: request.body, as: UTF8.self) : ""
        let body = ZitadelURL("https://x/?\(text.replacingOccurrences(of: "+", with: "%20"))")?.queryItems ?? []
        let seen = ZitadelFakeRequest(url: url, headers: request.headers, body: body)
        let override = locked { state in
            state.requests.append(seen)
            return state.answers[url.path]
        }
        if let override { return override() }
        switch url.path {
        case "/.well-known/openid-configuration":
            return json([
                "issuer": .string(issuer), "authorization_endpoint": .string("\(issuer)/authorize"),
                "token_endpoint": .string("\(issuer)/token"), "jwks_uri": .string("\(issuer)/keys"),
                "introspection_endpoint": .string("\(issuer)/introspect"),
                "revocation_endpoint": .string("\(issuer)/revoke"),
                "end_session_endpoint": .string("\(issuer)/logout"),
                "code_challenge_methods_supported": ["S256"],
            ])
        case "/authorize":
            let target = url.queryValue("redirect_uri") ?? ""
            guard let back = ZitadelURL(target), back.isSecure, back.userInfo == nil, !target.contains("#") else {
                return json(["error": "invalid_request"], status: 400)
            }
            let code = UUID().uuidString
            locked { $0.codes[code] = url.queryValue("nonce") ?? "" }
            var headers = ZitadelHeaders()
            headers.set(
                "location",
                back.addingQuery([("code", code), ("state", url.queryValue("state") ?? "")]).description)
            return ZitadelHttpResponse(status: 302, headers: headers)
        case "/keys":
            let key = try publicKey()
            var jwk = key.jwk
            jwk["alg"] = .string(key.algorithm)
            if let id = key.keyId { jwk["kid"] = .string(id.value) }
            return json(["keys": .array([.object(jwk)])])
        case "/token":
            let grant = seen.value("grant_type") ?? ""
            let service = grant == "client_credentials" || grant.hasSuffix(":jwt-bearer")
            let resources = body.filter { $0.0 == "resource" }.map(\.1)
            let (nonce, count) = locked { state in
                let code = seen.value("code") ?? ""
                let nonce = state.codes.removeValue(forKey: code) ?? state.nonce
                state.count += 1
                return (nonce, state.count)
            }
            let access: String
            if service {
                access = try await serviceToken(clientId: clientId, audience: resources.first ?? clientId)
            } else {
                var claims = ZitadelJSONObject([("jti", .string("\(count)"))])
                if !resources.isEmpty { claims["aud"] = ZitadelJSON(resources) }
                access = try await token(claims)
            }
            let id = try await token(
                ZitadelJSONObject([("aud", .string(clientId)), ("nonce", nonce.map { .string($0) } ?? .null)]),
                type: "JWT")
            return json([
                "access_token": .string(access), "id_token": .string(id),
                "refresh_token": .string("refresh-\(count)"), "token_type": "Bearer", "expires_in": ZitadelJSON(300),
            ])
        case "/introspect":
            let key = try publicKey()
            guard
                let claims = try? await ZitadelJwt(clock: clock).verify(
                    seen.value("token") ?? "", keys: { _ in [key] })
            else { return json(["active": false]) }
            var out = claims
            out["active"] = true
            return json(.object(out))
        case "/revoke":
            locked { $0.revoked.append(seen.value("token") ?? "") }
            return ZitadelHttpResponse(status: 200)
        default:
            return ZitadelHttpResponse(status: 404)
        }
    }
}

public func zitadelFakeOpaqueToken() throws -> ZitadelAccessToken {
    try ZitadelAccessToken(base64url(ZitadelSystemRandom().bytes(24)))
}
