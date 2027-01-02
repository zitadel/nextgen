import Foundation

/// A request to the token, introspection or revocation endpoint.
public struct ZitadelTokenRequest: Sendable {
    public var url: String
    public var headers: ZitadelHeaders
    public var body: [(String, String)]
    public var issuer: String?
    public var clientId: ZitadelClientId?

    public init(
        url: String, headers: ZitadelHeaders = ZitadelHeaders(), body: [(String, String)] = [], issuer: String? = nil,
        clientId: ZitadelClientId? = nil
    ) {
        self.url = url
        self.headers = headers
        self.body = body
        self.issuer = issuer
        self.clientId = clientId
    }

    /// Sets a parameter, so that it appears one time.
    public mutating func set(_ name: String, _ value: String) {
        if let index = body.firstIndex(where: { $0.0 == name }) {
            body[index].1 = value
            body = body.enumerated().filter { $0.offset == index || $0.element.0 != name }.map(\.element)
        } else {
            body.append((name, value))
        }
    }

    public func value(_ name: String) -> String? { body.first { $0.0 == name }?.1 }
}

/// How the application proves who it is.
public protocol ZitadelCredential: Sendable {
    func authenticate(_ request: ZitadelTokenRequest) async throws -> ZitadelTokenRequest
}

public struct ZitadelPublicCredential: ZitadelCredential {
    private let clientId: ZitadelClientId
    public init(_ clientId: ZitadelClientId) { self.clientId = clientId }

    public func authenticate(_ request: ZitadelTokenRequest) async throws -> ZitadelTokenRequest {
        var request = request
        request.set("client_id", clientId.value)
        return request
    }
}

public struct ZitadelSecretCredential: ZitadelCredential {
    public enum Placement: Sendable { case header, body }

    private let clientId: ZitadelClientId
    private let secret: ZitadelSecret
    private let placement: Placement

    public init(_ clientId: ZitadelClientId, _ secret: ZitadelSecret, placement: Placement = .header) {
        self.clientId = clientId
        self.secret = secret
        self.placement = placement
    }

    public func authenticate(_ request: ZitadelTokenRequest) async throws -> ZitadelTokenRequest {
        var request = request
        if placement == .body {
            request.set("client_id", clientId.value)
            request.set("client_secret", secret.reveal())
            return request
        }
        // RFC 6749 section 2.3.1: both parts are form encoded before the Basic encoding.
        let pair = "\(ZitadelForm.encodeComponent(clientId.value)):\(ZitadelForm.encodeComponent(secret.reveal()))"
        request.headers.set("authorization", "Basic \(Data(pair.utf8).base64EncodedString())")
        return request
    }
}

/// `private_key_jwt`: an assertion that the application signs.
public struct ZitadelSignedCredential: ZitadelCredential {
    private let clientId: ZitadelClientId?
    private let signer: any ZitadelSigner
    private let clock: any ZitadelClock
    private let audience: String?

    public init(
        _ signer: any ZitadelSigner, clientId: ZitadelClientId? = nil,
        clock: any ZitadelClock = ZitadelSystemClock(), audience: String? = nil
    ) {
        self.signer = signer
        self.clientId = clientId
        self.clock = clock
        self.audience = audience
    }

    public func authenticate(_ request: ZitadelTokenRequest) async throws -> ZitadelTokenRequest {
        let now = Int(clock.now().timeIntervalSince1970.rounded(.down))
        guard let id = clientId ?? request.clientId else { throw ZitadelAuthError.config("clientId") }
        let claims: ZitadelJSON = [
            "iss": .string(id.value), "sub": .string(id.value),
            "aud": .string(audience ?? request.issuer ?? ZitadelURL(request.url)?.origin ?? request.url),
            "iat": ZitadelJSON(now), "exp": ZitadelJSON(now + 60), "jti": .string(UUID().uuidString.lowercased()),
        ]
        var request = request
        request.set("client_id", id.value)
        request.set("client_assertion_type", "urn:ietf:params:oauth:client-assertion-type:jwt-bearer")
        request.set(
            "client_assertion",
            try await ZitadelJwt().sign(
                claims, signer: signer, header: ZitadelJSONObject([("typ", "client-authentication+jwt")])))
        return request
    }
}
