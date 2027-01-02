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
            if issuer.utf8.last == UInt8(ascii: "/"), let named = source["issuer"]?.string,
                Array(named.utf8) == Array(issuer.utf8.dropLast())
            {
                throw ZitadelAuthError.config("issuer")
            }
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

/// Reads and caches the metadata of an issuer. While the server fails for a short time, the old copy is used for
/// 24 hours at most, and the server is asked again after 30 seconds. An invalid answer is an error.
public struct ZitadelDiscovery: Sendable {
    private static let freshSeconds = 3600
    private static let retrySeconds = 30
    private static let keptSeconds = 86_400

    private struct Temporary: Error { let error: ZitadelAuthError }
    private struct Invalid: Error { let error: ZitadelAuthError }

    private let services: ZitadelServices

    public init(_ services: ZitadelServices) { self.services = services }

    public func discover(_ issuer: String) async throws -> ZitadelServerMetadata {
        let key = "zitadel:metadata:\(issuer)"
        var old: ZitadelServerMetadata?
        if let cached = (try? await services.cache.get(key)) ?? nil,
            let entry = (try? ZitadelJSON.parse(cached))?.object,
            let until = entry["until"]?.int, let document = entry["document"],
            let found = try? ZitadelServerMetadata.parse(document, issuer: issuer)
        {
            if until > services.seconds { return found }
            old = found
        }
        if let old {
            let added = try? await services.cache.addIfAbsent(
                "zitadel:metadata-retry:\(issuer)", lifeSeconds: Self.retrySeconds)
            if added == false { return old }
        }
        do {
            return try await fetch(issuer, key: key)
        } catch let failure as Temporary {
            if let old { return old }
            throw failure.error
        } catch let failure as Invalid {
            if old != nil { try? await services.cache.put(key, "{}", lifeSeconds: 1) }
            throw failure.error
        }
    }

    private func fetch(_ issuer: String, key: String) async throws -> ZitadelServerMetadata {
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
            do {
                response = try await services.send(
                    ZitadelHttpRequest(url: address, headers: ["accept": "application/json"]))
            } catch {
                try Task.checkCancellation()
                throw Temporary(error: ZitadelAuthError(.serverUnavailable, cause: error))
            }
            if response.ok {
                let document: ZitadelJSON
                do {
                    guard response.body.count <= 1_048_576 else { throw ZitadelReason("the answer is too large") }
                    document = try ZitadelJSON.parse(response.body)
                } catch {
                    throw Invalid(error: ZitadelAuthError(.serverUnavailable, cause: error))
                }
                let metadata: ZitadelServerMetadata
                do {
                    metadata = try ZitadelServerMetadata.parse(document, issuer: issuer)
                } catch let error as ZitadelAuthError {
                    throw Invalid(error: error)
                }
                try? await services.cache.put(
                    key, "{\"until\":\(services.seconds + Self.freshSeconds),\"document\":\(document.text())}",
                    lifeSeconds: Self.keptSeconds)
                return metadata
            }
            down = down || response.status >= 500 || response.status == 429
        }
        if down { throw Temporary(error: ZitadelAuthError(.serverUnavailable)) }
        throw Invalid(error: ZitadelAuthError(.serverRefused))
    }
}
