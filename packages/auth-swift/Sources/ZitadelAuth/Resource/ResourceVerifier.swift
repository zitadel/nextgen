import Foundation

private func requireAccessToken(_ token: String, _ want: String?) throws {
    let claims = try ZitadelJwt.peek(token)
    guard let data = Base64URL.decode(String(token.prefix { $0 != "." })),
        let header = (try? ZitadelJSON.parse(data))?.object
    else { throw ZitadelAuthError(.tokenInvalid) }
    func name(_ value: String?) -> String {
        let lower = (value ?? "").lowercased()
        return lower.hasPrefix("application/") ? String(lower.dropFirst(12)) : lower
    }
    let type = name(header["typ"]?.string)
    let idOnly = ["nonce", "at_hash", "sid", "azp", "events"]
    let access =
        if let want {
            type == name(want)
        } else {
            type == "at+jwt"
                || ((type == "jwt" || type == "") && !idOnly.contains { claims[$0] != nil }
                    && claims["jti"]?.string != nil)
        }
    guard access else { throw ZitadelAuthError(.tokenInvalid) }
}

/// Checks a signed access token without a call for each one.
public struct ZitadelLocalVerifier: ZitadelTokenVerifier {
    private let jwt: ZitadelJwt
    private let keys: @Sendable () async throws -> @Sendable (String?) async throws -> [ZitadelPublicKey]
    private let dialect: any ZitadelDialect

    public init(
        keys: @escaping @Sendable () async throws -> @Sendable (String?) async throws -> [ZitadelPublicKey],
        dialect: any ZitadelDialect, clock: any ZitadelClock = ZitadelSystemClock(), leewaySeconds: Int = 60,
        algorithms: [any ZitadelAlgorithm] = ZitadelStandardAlgorithms.all
    ) {
        jwt = ZitadelJwt(algorithms: algorithms, clock: clock, leewaySeconds: leewaySeconds)
        self.keys = keys
        self.dialect = dialect
    }

    public func verify(_ token: ZitadelAccessToken, expecting want: ZitadelExpectation) async throws
        -> ZitadelPrincipal
    {
        try want.check()
        let keys = try await keys()
        try requireAccessToken(token.reveal(), want.tokenType)
        let claims = try await jwt.verify(
            token.reveal(), keys: keys,
            expecting: ZitadelJwtExpectation(issuer: want.issuer.value, audiences: want.audiences.map(\.value)))
        return try dialect.principal(claims, token: token)
    }
}

/// Asks the server about the token.
public struct ZitadelRemoteVerifier: ZitadelTokenVerifier {
    private let client: ZitadelTokenClient
    private let dialect: any ZitadelDialect
    private let services: ZitadelServices
    private let cacheForSeconds: Int

    public init(
        _ client: ZitadelTokenClient, services: ZitadelServices, cacheForSeconds: Int = 0,
        dialect: any ZitadelDialect = ZitadelV5Dialect()
    ) {
        self.client = client
        self.services = services
        self.cacheForSeconds = cacheForSeconds
        self.dialect = dialect
    }

    public func verify(_ token: ZitadelAccessToken, expecting want: ZitadelExpectation) async throws
        -> ZitadelPrincipal
    {
        try want.check()
        guard want.tokenType == nil else { throw ZitadelAuthError(.tokenInvalid) }
        let key = "zitadel:introspection:\(sha256URL(token.reveal()))"
        var claims: ZitadelClaims?
        if cacheForSeconds > 0, let value = try? await services.cache.get(key) {
            claims = try? ZitadelJSON.parse(value).object
        }
        let fresh = claims == nil
        let found: ZitadelClaims
        if let claims {
            found = claims
        } else {
            found = try await client.introspect(token)
        }
        let now = services.clock.now().timeIntervalSince1970
        // Some servers call a refresh token active. It is no access token.
        guard found["active"]?.bool == true, found["token_type"]?.string?.lowercased() != "refresh_token" else {
            throw ZitadelAuthError(.tokenInvalid)
        }
        // Without an end, a token would stay good when the server forgets it.
        guard let expires = found["exp"]?.number, found["nbf"]?.number.map({ $0 <= now + 60 }) ?? true else {
            throw ZitadelAuthError(.tokenInvalid)
        }
        if expires <= now { throw ZitadelAuthError(.tokenExpired) }
        let audience = found["aud"]?.strings ?? found["aud"]?.string.map { [$0] } ?? []
        guard sameText(found["iss"]?.string, want.issuer.value),
            want.audiences.contains(where: { audience.contains($0.value) })
        else { throw ZitadelAuthError(.tokenInvalid) }
        let life = min(Double(cacheForSeconds), expires - now)
        if fresh, life >= 1 {
            // A cache failure is not an answer.
            try? await services.cache.put(key, ZitadelJSON.object(found).text(), lifeSeconds: Int(life))
        }
        return try dialect.principal(found, token: token)
    }
}

/// Checks a signed token locally and asks the server about every other one.
public struct ZitadelTokenFormVerifier: ZitadelTokenVerifier {
    private let local: any ZitadelTokenVerifier
    private let remote: any ZitadelTokenVerifier

    public init(local: any ZitadelTokenVerifier, remote: any ZitadelTokenVerifier) {
        self.local = local
        self.remote = remote
    }

    public func verify(_ token: ZitadelAccessToken, expecting want: ZitadelExpectation) async throws
        -> ZitadelPrincipal
    {
        try await (ZitadelJwt.looksLike(token.reveal()) ? local : remote).verify(token, expecting: want)
    }
}
