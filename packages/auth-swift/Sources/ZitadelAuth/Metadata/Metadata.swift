import Foundation

/// The metadata of an authorization server. Only secure endpoints are kept.
public struct ZitadelServerMetadata: Sendable, Equatable {
    public var issuer: String
    public var authorizationEndpoint: String?
    public var tokenEndpoint: String
    public var keysURL: String?
    public var introspectionEndpoint: String?
    public var revocationEndpoint: String?
    public var endSessionEndpoint: String?
    public var userinfoEndpoint: String?
    public var authorizationResponseIssParameterSupported = false
    public var clientIdMetadataDocumentSupported = false
    public var dpopSigningAlgValuesSupported: [String]?

    public init(
        issuer: String, authorizationEndpoint: String? = nil, tokenEndpoint: String, keysURL: String? = nil,
        introspectionEndpoint: String? = nil, revocationEndpoint: String? = nil, endSessionEndpoint: String? = nil,
        userinfoEndpoint: String? = nil
    ) {
        self.issuer = issuer
        self.authorizationEndpoint = authorizationEndpoint
        self.tokenEndpoint = tokenEndpoint
        self.keysURL = keysURL
        self.introspectionEndpoint = introspectionEndpoint
        self.revocationEndpoint = revocationEndpoint
        self.endSessionEndpoint = endSessionEndpoint
        self.userinfoEndpoint = userinfoEndpoint
    }

    /// Reads a document. The issuer must be the configured one, character for character.
    public static func parse(_ document: ZitadelJSON, issuer: String) throws -> ZitadelServerMetadata {
        guard let source = document.object else { throw ZitadelAuthError(.serverRefused) }
        guard let found = source["issuer"]?.string, Array(found.utf8) == Array(issuer.utf8) else {
            throw ZitadelAuthError(.issuerMismatch)
        }
        func endpoint(_ name: String) -> String? { source[name]?.string.flatMap { isSecureURL($0) ? $0 : nil } }
        guard let token = endpoint("token_endpoint") else { throw ZitadelAuthError(.serverRefused) }
        var out = ZitadelServerMetadata(
            issuer: issuer, authorizationEndpoint: endpoint("authorization_endpoint"), tokenEndpoint: token,
            keysURL: endpoint("jwks_uri"), introspectionEndpoint: endpoint("introspection_endpoint"),
            revocationEndpoint: endpoint("revocation_endpoint"), endSessionEndpoint: endpoint("end_session_endpoint"),
            userinfoEndpoint: endpoint("userinfo_endpoint"))
        out.authorizationResponseIssParameterSupported =
            source["authorization_response_iss_parameter_supported"]?.bool == true
        out.clientIdMetadataDocumentSupported = source["client_id_metadata_document_supported"]?.bool == true
        out.dpopSigningAlgValuesSupported = source["dpop_signing_alg_values_supported"]?.strings
        return out
    }
}

public struct ZitadelDiscovery: Sendable {
    private let services: ZitadelServices

    public init(_ services: ZitadelServices) { self.services = services }

    public func discover(_ issuer: String) async throws -> ZitadelServerMetadata {
        let key = "zitadel:metadata:\(issuer)"
        if let cached = try await services.cache.get(key) {
            return try ZitadelServerMetadata.parse(try ZitadelJSON.parse(cached), issuer: issuer)
        }
        guard let url = ZitadelURL(issuer) else { throw ZitadelAuthError.config("issuer") }
        services.observe("metadata.fetch")
        let base = issuer.hasSuffix("/") ? String(issuer.dropLast()) : issuer
        let path = url.path.hasSuffix("/") ? String(url.path.dropLast()) : url.path
        let addresses = [
            "\(base)/.well-known/openid-configuration",
            "\(url.origin)/.well-known/oauth-authorization-server\(path)",
        ]
        // An outage at one address is no refusal because the other one is unknown.
        var down = false
        for address in addresses {
            let response: ZitadelHttpResponse
            var document: ZitadelJSON?
            do {
                response = try await services.send(
                    ZitadelHttpRequest(url: address, headers: ["accept": "application/json"]))
                if response.ok {
                    guard response.body.count <= 1_048_576 else { throw ZitadelReason("the answer is too large") }
                    document = try ZitadelJSON.parse(response.body)
                }
            } catch {
                try Task.checkCancellation()
                throw ZitadelAuthError(.serverUnavailable, cause: error)
            }
            if let document {
                let metadata = try ZitadelServerMetadata.parse(document, issuer: issuer)
                try await services.cache.put(key, document.text(), lifeSeconds: 3600)
                return metadata
            }
            down = down || response.status >= 500
        }
        throw ZitadelAuthError(down ? .serverUnavailable : .serverRefused)
    }
}
