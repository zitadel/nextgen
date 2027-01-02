import Foundation

/// The protected resource metadata of an API, RFC 9728.
public struct ZitadelResourceDocument: Sendable {
    public let url: String
    public let json: ZitadelJSON

    public init(
        resource: ZitadelResourceUrl, issuers: [String], scopes: [ZitadelScope] = [],
        proofs: [any ZitadelProofChecker] = []
    ) throws {
        guard let address = ZitadelURL(resource.value) else { throw ZitadelAuthError.config("resource") }
        url = "\(address.origin)/.well-known/oauth-protected-resource\(address.path == "/" ? "" : address.path)"
        var fields = ZitadelJSONObject([
            ("resource", .string(resource.value)), ("authorization_servers", ZitadelJSON(issuers)),
        ])
        if !scopes.isEmpty { fields["scopes_supported"] = ZitadelJSON(scopes.map(\.value)) }
        fields["bearer_methods_supported"] = ZitadelJSON(["header"])
        if let dpop = schemeChecker(proofs) {
            fields["dpop_signing_alg_values_supported"] = ZitadelJSON(dpop.algorithms)
            if !allowsBearer(proofs) { fields["dpop_bound_access_tokens_required"] = true }
        }
        json = .object(fields)
    }

    public var response: ZitadelHttpResponse {
        var headers = ZitadelHeaders()
        headers.set("content-type", "application/json")
        headers.set("access-control-allow-origin", "*")
        return ZitadelHttpResponse(status: 200, headers: headers, body: Data(json.text().utf8))
    }
}

public struct ZitadelProtectedResourceOptions: Sendable {
    public var audiences: [ZitadelAudience]
    public var tokenType: String?
    public var scopes: [ZitadelScope]
    public var roles: [ZitadelRole]
    public var callers: [ZitadelPrincipalKind]
    public var proofs: [any ZitadelProofChecker]
    public var problemDetails: Bool

    public init(
        audiences: [ZitadelAudience] = [], tokenType: String? = nil, scopes: [ZitadelScope] = [],
        roles: [ZitadelRole] = [], callers: [ZitadelPrincipalKind] = [.user],
        proofs: [any ZitadelProofChecker] = [], problemDetails: Bool = false
    ) {
        self.audiences = audiences
        self.tokenType = tokenType
        self.scopes = scopes
        self.roles = roles
        self.callers = callers
        self.proofs = proofs
        self.problemDetails = problemDetails
    }
}

/// An API that accepts access tokens. It is its own guard.
public final class ZitadelProtectedResource: ZitadelGuardInterface {
    public let expectation: ZitadelExpectation
    public let document: ZitadelResourceDocument
    private let options: ZitadelProtectedResourceOptions
    private let verifier: any ZitadelTokenVerifier
    private let address: ZitadelResourceUrl
    private let permissions: ZitadelPermissions
    /// What the guards of the instance have in common, so that they share the caller.
    let owner: GuardOwner?

    public convenience init(
        _ address: ZitadelResourceUrl, issuer: ZitadelIssuer, verifier: any ZitadelTokenVerifier,
        options: ZitadelProtectedResourceOptions = ZitadelProtectedResourceOptions()
    ) throws {
        try self.init(address, issuer: issuer, verifier: verifier, options: options, owner: nil)
    }

    init(
        _ address: ZitadelResourceUrl, issuer: ZitadelIssuer, verifier: any ZitadelTokenVerifier,
        options: ZitadelProtectedResourceOptions, owner: GuardOwner?,
        permissions: ZitadelPermissions = ZitadelPermissions()
    ) throws {
        let audiences = options.audiences.isEmpty ? [try ZitadelAudience(address.value)] : options.audiences
        expectation = ZitadelExpectation(
            issuer: issuer, audiences: audiences,
            tokenType: options.tokenType)
        try expectation.check()
        guard !options.callers.isEmpty else { throw ZitadelAuthError.config("callers") }
        document = try ZitadelResourceDocument(
            resource: address, issuers: [issuer.value], scopes: options.scopes, proofs: options.proofs)
        self.options = options
        self.verifier = verifier
        self.address = address
        self.permissions = permissions
        self.owner = owner
    }

    public func `guard`() -> ZitadelProtectedResource { self }

    /// Asks the deciders of the application, as the guards do. A decider that fails denies, and an outage
    /// stays an outage.
    private func permitted(_ principal: ZitadelPrincipal, _ subject: ZitadelSubject) async throws -> Bool {
        do {
            let answers = try await permissions.decide([ZitadelQuestion(principal: principal, subject: subject)])
            return answers.first?.allowed == true
        } catch {
            if (error as? ZitadelAuthError)?.code.isTemporary == true { throw error }
            return false
        }
    }

    public func decide(_ request: ZitadelHttpRequest, context: ZitadelGuardContext) async -> ZitadelGuardResult {
        let details = options.problemDetails
        let sent = readToken(request)
        func challenges(error: String? = nil, scope: [String]? = nil) -> [ZitadelChallenge] {
            bindingChallenges(
                ZitadelChallenge(error: error, scope: scope, resourceMetadata: document.url), scheme: sent.scheme,
                checkers: options.proofs)
        }
        // Every 401 says which scopes a login needs.
        let needed = options.scopes.isEmpty ? nil : options.scopes.map(\.value)
        if sent.invalid {
            return .refuse(
                ZitadelRefuse(
                    status: 400, code: .tokenInvalid, challenges: challenges(error: "invalid_request"),
                    problemDetails: details))
        }
        guard let token = sent.token else {
            return .refuse(
                ZitadelRefuse(
                    status: 401, code: .loginRequired, challenges: challenges(scope: needed), problemDetails: details))
        }
        func rejected(
            _ code: ZitadelErrorCode, _ error: String, _ headers: ZitadelHeaders = ZitadelHeaders(),
            _ cause: (any Error)? = nil
        ) -> ZitadelGuardResult {
            .refuse(
                ZitadelRefuse(
                    status: 401, code: code, challenges: challenges(error: error, scope: needed), headers: headers,
                    problemDetails: details, cause: cause))
        }
        let principal: ZitadelPrincipal
        do {
            principal = try await verifier.verify(try ZitadelAccessToken(token), expecting: expectation)
        } catch {
            let result = refusal(error, problemDetails: details)
            return result.status == 401
                ? rejected(result.code, "invalid_token", ZitadelHeaders(), error)
                : .refuse(result)
        }
        do {
            let binding = try await checkBinding(
                request, address: address.value, scheme: sent.scheme, claims: principal.claims,
                checkers: options.proofs)
            if let refused = binding.refusal {
                return refused.status != 401
                    ? .refuse(
                        refusal(refused.cause ?? ZitadelAuthError(.serverUnavailable), problemDetails: details))
                    : rejected(refused.code, refused.name, binding.headers, refused.cause)
            }
            func forbidden(_ found: [ZitadelChallenge] = []) -> ZitadelGuardResult {
                .refuse(
                    ZitadelRefuse(
                        status: 403, code: .permissionMissing, challenges: found, headers: binding.headers,
                        problemDetails: details))
            }
            guard options.callers.contains(principal.kind) else { return forbidden() }
            for scope in options.scopes {
                guard try await permitted(principal, .scope(scope)) else {
                    return forbidden(challenges(error: "insufficient_scope", scope: needed))
                }
            }
            if !options.roles.isEmpty && principal.team == nil { return forbidden() }
            for role in options.roles {
                guard try await permitted(principal, .role(role)) else { return forbidden() }
            }
            return .proceed(ZitadelProceed(principal: principal, headers: binding.headers))
        } catch {
            return .refuse(refusal(error, problemDetails: details))
        }
    }
}
