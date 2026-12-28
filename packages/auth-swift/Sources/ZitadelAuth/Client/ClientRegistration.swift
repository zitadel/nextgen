import Foundation

public struct ZitadelRegisteredClient: Sendable {
    public var clientId: ZitadelClientId
    public var credential: any ZitadelCredential
    public init(clientId: ZitadelClientId, credential: any ZitadelCredential) {
        self.clientId = clientId
        self.credential = credential
    }
}

/// How the MCP client is known to an authorization server.
public protocol ZitadelRegistration: Sendable {
    func client(_ server: ZitadelServerMetadata) async throws -> ZitadelRegisteredClient?
}

public struct ZitadelFixedRegistration: ZitadelRegistration {
    private let issuer: ZitadelIssuer
    private let registered: ZitadelRegisteredClient

    public init(issuer: ZitadelIssuer, clientId: ZitadelClientId, credential: (any ZitadelCredential)? = nil) {
        self.issuer = issuer
        registered = ZitadelRegisteredClient(
            clientId: clientId, credential: credential ?? ZitadelPublicCredential(clientId))
    }

    public func client(_ server: ZitadelServerMetadata) async throws -> ZitadelRegisteredClient? {
        server.issuer == issuer.value ? registered : nil
    }
}

public struct ZitadelClientInfo: Sendable {
    public var name: String
    public var redirectURLs: [String]
    public var applicationType: String?
    public var clientURL: String?
    public var logoURL: String?
    public var grantTypes: [String]
    public var responseTypes: [String]

    public init(
        name: String, redirectURLs: [String], applicationType: String? = nil, clientURL: String? = nil,
        logoURL: String? = nil, grantTypes: [String] = ["authorization_code", "refresh_token"],
        responseTypes: [String] = ["code"]
    ) {
        self.name = name
        self.redirectURLs = redirectURLs
        self.applicationType = applicationType
        self.clientURL = clientURL
        self.logoURL = logoURL
        self.grantTypes = grantTypes
        self.responseTypes = responseTypes
    }
}

private func isLocal(_ url: String) -> Bool {
    let lower = url.lowercased()
    guard lower.hasPrefix("http:") || lower.hasPrefix("https:") else { return true }
    return ["localhost", "127.0.0.1", "[::1]"].contains(ZitadelURL(url)?.host ?? "")
}

/// A Client ID Metadata Document, which the application serves at its address.
public struct ZitadelClientDocument: ZitadelRegistration {
    private let url: ZitadelURL
    private let signer: (any ZitadelSigner)?
    private let cacheForSeconds: Int
    public let json: ZitadelJSON

    public init(
        url: String, info: ZitadelClientInfo, signer: (any ZitadelSigner)? = nil, cacheForSeconds: Int = 3600
    ) throws {
        guard let parsed = ZitadelURL(url), parsed.scheme == "https", parsed.path != "/", !parsed.path.isEmpty,
            parsed.fragment == nil, parsed.userInfo == nil, !info.name.isEmpty, !info.redirectURLs.isEmpty,
            cacheForSeconds >= 0
        else { throw ZitadelAuthError.config("clientDocument") }
        self.url = parsed
        self.signer = signer
        self.cacheForSeconds = cacheForSeconds
        let key = try signer?.publicKey()
        var fields = ZitadelJSONObject([
            ("client_id", .string(parsed.description)), ("client_name", .string(info.name)),
            ("redirect_uris", ZitadelJSON(info.redirectURLs)),
            (
                "application_type",
                .string(info.applicationType ?? (info.redirectURLs.allSatisfy(isLocal) ? "native" : "web"))
            ),
        ])
        if let found = info.clientURL { fields["client_uri"] = .string(found) }
        if let found = info.logoURL { fields["logo_uri"] = .string(found) }
        fields["grant_types"] = ZitadelJSON(info.grantTypes)
        fields["response_types"] = ZitadelJSON(info.responseTypes)
        fields["token_endpoint_auth_method"] = key == nil ? "none" : "private_key_jwt"
        if let key {
            var jwk = key.jwk
            jwk["alg"] = .string(key.algorithm)
            jwk["use"] = "sig"
            if let id = key.keyId { jwk["kid"] = .string(id.value) }
            fields["jwks"] = ["keys": .array([.object(jwk)])]
        }
        json = .object(fields)
    }

    public func handler() -> ZitadelHandler {
        let body = Data(json.text().utf8)
        let path = url.path
        let cache = cacheForSeconds
        return { request in
            if request.address?.path != path { return ZitadelHttpResponse(status: 404) }
            var headers = ZitadelHeaders()
            if request.method != "GET", request.method != "HEAD" {
                headers.set("allow", "GET, HEAD")
                return ZitadelHttpResponse(status: 405, headers: headers)
            }
            headers.set("content-type", "application/json")
            headers.set("cache-control", "public, max-age=\(cache)")
            return ZitadelHttpResponse(status: 200, headers: headers, body: request.method == "HEAD" ? Data() : body)
        }
    }

    public func client(_ server: ZitadelServerMetadata) async throws -> ZitadelRegisteredClient? {
        guard server.clientIdMetadataDocumentSupported else { return nil }
        let clientId = try ZitadelClientId(url.description)
        let credential: any ZitadelCredential =
            signer.map { ZitadelSignedCredential($0, clientId: clientId) } ?? ZitadelPublicCredential(clientId)
        return ZitadelRegisteredClient(clientId: clientId, credential: credential)
    }
}
