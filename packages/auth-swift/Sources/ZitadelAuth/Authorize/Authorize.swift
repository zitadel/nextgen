import Foundation

/// The authorization request while the steps build it.
public struct ZitadelAuthorizeRequest: Sendable {
    public var params: [(String, String)]
    public var state: String?
    public var nonce: String?
    public var verifier: String?

    public init(params: [(String, String)] = []) { self.params = params }

    public func value(_ name: String) -> String? { params.first { $0.0 == name }?.1 }

    public mutating func set(_ name: String, _ value: String) {
        if let index = params.firstIndex(where: { $0.0 == name }) {
            params.removeAll { $0.0 == name }
            params.insert((name, value), at: min(index, params.count))
        } else {
            params.append((name, value))
        }
    }
}

/// The answer on the callback while the steps check it.
public struct ZitadelAuthorizeAnswer: Sendable {
    public var params: [(String, String)]
    public var state: String
    public var nonce: String
    public var verifier: String
    public var issuer: String
    public var issuerRequired: Bool

    public init(
        params: [(String, String)], state: String = "", nonce: String = "", verifier: String = "",
        issuer: String = "", issuerRequired: Bool = false
    ) {
        self.params = params
        self.state = state
        self.nonce = nonce
        self.verifier = verifier
        self.issuer = issuer
        self.issuerRequired = issuerRequired
    }

    public func values(_ name: String) -> [String] { params.filter { $0.0 == name }.map(\.1) }
}

/// One part of the authorization code flow.
public protocol ZitadelAuthorizeStep: Sendable {
    func prepare(_ request: ZitadelAuthorizeRequest) async throws -> ZitadelAuthorizeRequest
    func accept(_ answer: ZitadelAuthorizeAnswer) async throws -> ZitadelAuthorizeAnswer
}

extension ZitadelAuthorizeStep {
    public func prepare(_ request: ZitadelAuthorizeRequest) async throws -> ZitadelAuthorizeRequest { request }
    public func accept(_ answer: ZitadelAuthorizeAnswer) async throws -> ZitadelAuthorizeAnswer { answer }
}

func randomValue(_ random: any ZitadelRandom) -> String { Base64URL.encode(random.bytes(32)) }

public struct ZitadelStateStep: ZitadelAuthorizeStep {
    private let random: any ZitadelRandom
    public init(_ random: any ZitadelRandom = ZitadelSystemRandom()) { self.random = random }

    public func prepare(_ request: ZitadelAuthorizeRequest) async throws -> ZitadelAuthorizeRequest {
        var out = request
        out.state = randomValue(random)
        out.nonce = randomValue(random)
        out.set("state", out.state!)
        out.set("nonce", out.nonce!)
        return out
    }

    public func accept(_ answer: ZitadelAuthorizeAnswer) async throws -> ZitadelAuthorizeAnswer {
        guard !answer.state.isEmpty, answer.values("state").count == 1,
            constantTimeEqual(answer.values("state")[0], answer.state)
        else { throw ZitadelAuthError(.callbackInvalid) }
        return answer
    }
}

public struct ZitadelPkceStep: ZitadelAuthorizeStep {
    private let random: any ZitadelRandom
    public init(_ random: any ZitadelRandom = ZitadelSystemRandom()) { self.random = random }

    public func prepare(_ request: ZitadelAuthorizeRequest) async throws -> ZitadelAuthorizeRequest {
        var out = request
        out.verifier = randomValue(random)
        out.set("code_challenge", sha256URL(out.verifier!))
        out.set("code_challenge_method", "S256")
        return out
    }

    public func accept(_ answer: ZitadelAuthorizeAnswer) async throws -> ZitadelAuthorizeAnswer {
        guard !answer.verifier.isEmpty else { throw ZitadelAuthError(.callbackInvalid) }
        return answer
    }
}

/// RFC 9207: the callback names the issuer.
public struct ZitadelIssuerStep: ZitadelAuthorizeStep {
    public init() {}

    public func accept(_ answer: ZitadelAuthorizeAnswer) async throws -> ZitadelAuthorizeAnswer {
        let found = answer.values("iss").first
        if found.map({ !sameText($0, answer.issuer) }) ?? answer.issuerRequired {
            throw ZitadelAuthError(.issuerMismatch)
        }
        return answer
    }
}

public struct ZitadelResourceStep: ZitadelAuthorizeStep {
    private let resources: [ZitadelResourceUrl]
    public init(_ resources: [ZitadelResourceUrl]) { self.resources = resources }

    public func prepare(_ request: ZitadelAuthorizeRequest) async throws -> ZitadelAuthorizeRequest {
        var out = request
        out.params += resources.map { ("resource", $0.value) }
        return out
    }
}

/// How strong and how new a login must be.
public struct ZitadelAssurance: Sendable, Equatable {
    public var mfa: Bool
    public var maxAgeSeconds: Int?
    public var acr: [String]

    public init(mfa: Bool = false, maxAgeSeconds: Int? = nil, acr: [String] = []) {
        self.mfa = mfa
        self.maxAgeSeconds = maxAgeSeconds
        self.acr = acr
    }

    public var isEmpty: Bool { !mfa && (maxAgeSeconds ?? 0) == 0 && acr.isEmpty }

    /// The one JSON form of every library.
    public var json: ZitadelJSON {
        var out = ZitadelJSONObject()
        if mfa { out["mfa"] = true }
        if let maxAgeSeconds, maxAgeSeconds != 0 { out["maxAgeSeconds"] = ZitadelJSON(maxAgeSeconds) }
        if !acr.isEmpty { out["acrValues"] = ZitadelJSON(acr) }
        return .object(out)
    }

    public init?(json: ZitadelJSON?) {
        self.init(
            mfa: json?["mfa"]?.bool ?? false, maxAgeSeconds: json?["maxAgeSeconds"]?.int,
            acr: json?["acrValues"]?.strings ?? [])
        if isEmpty { return nil }
    }

    public func check() throws {
        if let maxAgeSeconds, maxAgeSeconds <= 0 { throw ZitadelAuthError.config("maxAgeSeconds") }
    }

    public func isMet(
        acr held: String?, amr: [String], authTime: Date?, now: Date, leewaySeconds: Int, mfaAcrValues: [String]
    ) -> Bool {
        if mfa, !amr.contains("mfa"), held.map({ !mfaAcrValues.contains($0) }) ?? true { return false }
        if !acr.isEmpty, held.map({ !acr.contains($0) }) ?? true { return false }
        guard let maxAgeSeconds else { return true }
        guard let authTime else { return false }
        return now.timeIntervalSince(authTime) <= Double(maxAgeSeconds + leewaySeconds)
    }
}

public struct ZitadelAssuranceStep: ZitadelAuthorizeStep {
    private let assurance: ZitadelAssurance
    private let mfaAcrValues: [String]

    public init(_ assurance: ZitadelAssurance, mfaAcrValues: [String] = ["mfa"]) throws {
        try assurance.check()
        self.assurance = assurance
        self.mfaAcrValues = mfaAcrValues
    }

    public func prepare(_ request: ZitadelAuthorizeRequest) async throws -> ZitadelAuthorizeRequest {
        var out = request
        let values = !assurance.acr.isEmpty ? assurance.acr : assurance.mfa ? mfaAcrValues : []
        if let age = assurance.maxAgeSeconds { out.set("max_age", String(age)) }
        if !values.isEmpty { out.set("acr_values", values.joined(separator: " ")) }
        return out
    }
}
