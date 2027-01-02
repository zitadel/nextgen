import Crypto
import Foundation
import ZitadelAuth

public let zitadelTestSecret = "0123456789abcdef0123456789abcdef"

public final class ZitadelFixedClock: ZitadelClock, @unchecked Sendable {
    private let lock = NSLock()
    private var time: Date

    public init(_ start: Date = Date(timeIntervalSince1970: 1_767_225_600)) { time = start }

    public func now() -> Date {
        lock.lock()
        defer { lock.unlock() }
        return time
    }

    public func advance(_ seconds: Double) {
        lock.lock()
        defer { lock.unlock() }
        time = time.addingTimeInterval(seconds)
    }
}

public struct ZitadelFixedRandom: ZitadelRandom {
    private let pattern: [UInt8]
    public init(_ bytes: [UInt8]) { pattern = bytes.isEmpty ? [0] : bytes }
    public func bytes(_ count: Int) -> Data { Data((0..<count).map { pattern[$0 % pattern.count] }) }
}

public final class ZitadelScriptedTransport: ZitadelHttpClient, @unchecked Sendable {
    public struct Failure: Error {}
    private let next: any ZitadelHttpClient
    private let lock = NSLock()
    private var seen: [ZitadelHttpRequest] = []
    private var failures = 0

    public init(_ next: any ZitadelHttpClient) { self.next = next }

    public var calls: [ZitadelHttpRequest] {
        lock.lock()
        defer { lock.unlock() }
        return seen
    }

    public func failNext(_ count: Int) {
        lock.lock()
        defer { lock.unlock() }
        failures = count
    }

    private func record(_ request: ZitadelHttpRequest) -> Bool {
        lock.lock()
        defer { lock.unlock() }
        seen.append(request)
        if failures > 0 {
            failures -= 1
            return true
        }
        return false
    }

    public func send(_ request: ZitadelHttpRequest) async throws -> ZitadelHttpResponse {
        if record(request) { throw Failure() }
        return try await next.send(request)
    }
}

private struct EcSigner: ZitadelSigner {
    let key: P256.Signing.PrivateKey
    let published: ZitadelPublicKey
    func sign(_ data: Data) async throws -> Data { try key.signature(for: data).rawRepresentation }
    func publicKey() -> ZitadelPublicKey { published }
}

/// An ES256 signer with a new key.
public func zitadelFakeSigner(keyId: String = "key-1") -> any ZitadelSigner {
    let key = P256.Signing.PrivateKey()
    let raw = key.publicKey.rawRepresentation
    let jwk = ZitadelJSONObject([
        ("kty", "EC"), ("crv", "P-256"), ("x", .string(base64url(raw.prefix(32)))),
        ("y", .string(base64url(raw.suffix(32)))),
    ])
    return EcSigner(
        key: key,
        published: ZitadelPublicKey(jwk: jwk, algorithm: "ES256", keyId: try? ZitadelKeyId(keyId)))
}

/// A session as a finished login leaves it.
public func zitadelFakeUserSession(
    userId: String = "user-1", team: String? = nil, claims: ZitadelJSONObject? = nil,
    clock: any ZitadelClock = ZitadelFixedClock()
) throws -> ZitadelUserSession {
    let now = clock.now()
    return ZitadelUserSession(
        id: try ZitadelSessionId("session-1"), userId: try ZitadelUserId(userId),
        team: try team.map(ZitadelTeamId.init),
        claims: claims ?? ZitadelClaims(),
        tokens: ZitadelTokenSet(
            accessToken: try ZitadelAccessToken("fake-access-token"), expiresAt: now.addingTimeInterval(3600)),
        createdAt: now, lastUsed: now, clock: clock)
}

public struct ZitadelFakeUser: Sendable {
    public let name: String
    private var roles: [ZitadelRole] = []
    private var scopes: [ZitadelScope] = []
    private var team: ZitadelTeamId?
    private var service = false
    private var mfa = false

    public static func named(_ name: String) -> ZitadelFakeUser { ZitadelFakeUser(name: name) }

    private init(name: String) { self.name = name }

    private func with(_ change: (inout ZitadelFakeUser) -> Void) -> ZitadelFakeUser {
        var copy = self
        change(&copy)
        return copy
    }

    public func withRole(_ role: ZitadelRole) -> ZitadelFakeUser { with { $0.roles.append(role) } }
    public func inTeam(_ team: ZitadelTeamId) -> ZitadelFakeUser { with { $0.team = team } }
    public func withScope(_ scope: ZitadelScope) -> ZitadelFakeUser { with { $0.scopes.append(scope) } }
    public func withMfa() -> ZitadelFakeUser { with { $0.mfa = true } }
    public func asService() -> ZitadelFakeUser { with { $0.service = true } }

    /// The claims of the tokens of this user, in the form of Nextgen and of ZITADEL v4.
    /// A claim set to `.null` is left out.
    public func claims() -> ZitadelJSONObject {
        let team = self.team?.value ?? "team-1"
        var out = ZitadelJSONObject([("sub", .string(name))])
        if service {
            out["client_id"] = .string(name)
            out["auth_time"] = .null
            out["sid"] = .null
        } else {
            out["auth_time"] = ZitadelJSON(1_767_225_600)
            out["sid"] = .string("session-of-\(name)")
        }
        if mfa { out["amr"] = ["mfa"] }
        if !scopes.isEmpty { out["scope"] = .string(scopes.map(\.value).joined(separator: " ")) }
        out["urn:zitadel:iam:user:resourceowner:id"] = .string(team)
        out["urn:zitadel:iam:org:project:roles"] = .object(
            ZitadelJSONObject(roles.map { ($0.value, .object(ZitadelJSONObject([(team, "example.com")]))) }))
        out["team_id"] = .string(team)
        if !roles.isEmpty { out["roles"] = ZitadelJSON(roles.map(\.value)) }
        return out
    }

    /// A request that carries the session cookie of this user.
    public func request(
        _ method: String, _ path: String, clock: any ZitadelClock = ZitadelFixedClock()
    ) async throws -> ZitadelHttpRequest {
        let source = ZitadelCookieSession(
            sealer: try ZitadelSealer([try ZitadelSecret(zitadelTestSecret)]),
            lifetime: ZitadelLifetime(idleSeconds: 3600, maxSeconds: 86_400), clock: clock)
        let cookies = try await source.save(
            try zitadelFakeUserSession(
                userId: name, team: team?.value ?? "team-1", claims: claims(), clock: clock))
        var headers = ZitadelHeaders()
        headers.set("cookie", cookies.map { String($0.prefix { $0 != ";" }) }.joined(separator: "; "))
        return ZitadelHttpRequest(method: method, url: "https://app.example.com\(path)", headers: headers)
    }
}

func base64url(_ data: Data) -> String {
    data.base64EncodedString().replacingOccurrences(of: "+", with: "-").replacingOccurrences(of: "/", with: "_")
        .replacingOccurrences(of: "=", with: "")
}
