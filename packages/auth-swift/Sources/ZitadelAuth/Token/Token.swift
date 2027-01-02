import Foundation

/// Gives an access token for calls to an API.
public protocol ZitadelTokenSource: Sendable {
    func token() async throws -> ZitadelAccessToken
    /// The proof that goes with each request, if the token is bound to a key.
    var proof: (any ZitadelProofSender)? { get }
}

/// The revoked tokens and the cache keys of the sources of one `ZitadelTokens`.
final class ZitadelRevocations: @unchecked Sendable {
    private let lock = NSLock()
    private var digests: Set<String> = []
    private var oldest: [String] = []
    private var keys: Set<String> = []

    /// Remembers the digest of the token, for the last 10,000 of them, and gives the watched keys.
    func revoke(_ token: String) -> [String] {
        let digest = sha256URL(token)
        return lock.withLock {
            if digests.insert(digest).inserted { oldest.append(digest) }
            if oldest.count > 10_000 { digests.remove(oldest.removeFirst()) }
            return Array(keys)
        }
    }

    func has(_ token: String) -> Bool {
        let digest = sha256URL(token)
        return lock.withLock { digests.contains(digest) }
    }

    func watch(_ key: String) { lock.withLock { _ = keys.insert(key) } }

    /// Replaces the cache entry with one that reads as absent, if it holds the token. A failing cache is ignored.
    static func forget(_ services: ZitadelServices, _ sealer: ZitadelSealer, _ key: String, _ token: String) async {
        await Task {
            guard let sealed = try? await services.cache.get(key), let plain = sealer.open("service-token", sealed),
                let cached = try? ZitadelJSON.parse(plain), cached["Token"]?.string == token
            else { return }
            try? await services.cache.put(key, "", lifeSeconds: 1)
        }.value
    }
}

/// A token for the application itself, cached until 30 seconds before it expires.
public actor ZitadelServiceTokenSource: ZitadelTokenSource {
    private let client: ZitadelTokenClient
    private let services: ZitadelServices
    private let sealer: ZitadelSealer?
    private let grant: any ZitadelGrant
    private let id: String
    private var held: (token: ZitadelAccessToken, until: Date)?
    private var pending: Task<ZitadelAccessToken, any Error>?
    private let revocations: ZitadelRevocations
    public nonisolated let proof: (any ZitadelProofSender)?

    public init(
        client: ZitadelTokenClient, services: ZitadelServices, sealer: ZitadelSealer? = nil,
        scopes: [ZitadelScope] = [], resources: [ZitadelResourceUrl] = [], grant: (any ZitadelGrant)? = nil,
        id: String? = nil, proof: (any ZitadelProofSender)? = nil
    ) {
        self.init(
            client: client, services: services, sealer: sealer, scopes: scopes, resources: resources, grant: grant,
            id: id, proof: proof, revocations: ZitadelRevocations())
    }

    init(
        client: ZitadelTokenClient, services: ZitadelServices, sealer: ZitadelSealer? = nil,
        scopes: [ZitadelScope] = [], resources: [ZitadelResourceUrl] = [], grant: (any ZitadelGrant)? = nil,
        id: String? = nil, proof: (any ZitadelProofSender)? = nil, revocations: ZitadelRevocations
    ) {
        self.revocations = revocations
        self.proof = proof
        self.client = client
        self.services = services
        // Another grant without a name of its own can be another client.
        self.sealer = grant == nil || id != nil ? sealer : nil
        self.grant = grant ?? ZitadelServiceGrant(scopes: scopes, resources: resources)
        // A bound token works with one key only, so keys never share a token.
        let print = (try? (proof as? ZitadelDPoPSender)?.thumbprint()).map { "\0dpop:\($0)" } ?? ""
        self.id = [
            (id ?? "") + print, resources.map(\.value).joined(separator: " "),
            scopes.map(\.value).joined(separator: " "),
        ].joined(separator: "\0")
    }

    public func token() async throws -> ZitadelAccessToken {
        try Task.checkCancellation()
        if let held, held.until > services.clock.now(), !revocations.has(held.token.reveal()) { return held.token }
        if let pending { return try await awaitShared(pending) }
        let work = Task {
            defer { self.pending = nil }
            return try await self.fetch()
        }
        pending = work
        return try await awaitShared(work)
    }

    private func fetch() async throws -> ZitadelAccessToken {
        let key = "zitadel:token:\(sha256URL(id))"
        let now = services.clock.now()
        if sealer != nil { revocations.watch(key) }
        if let sealer, let sealed = try await services.cache.get(key), let plain = sealer.open("service-token", sealed),
            let cached = try? ZitadelJSON.parse(plain), let token = cached["Token"]?.string,
            let expires = cached["Expires"]?.string.flatMap(parseRFC3339)
        {
            let until = expires.addingTimeInterval(-30)
            if until > now, !revocations.has(token) {
                let found = try ZitadelAccessToken(token)
                held = (found, until)
                return found
            }
        }
        let set = try await client.request(grant)
        let until = (set.expiresAt ?? now.addingTimeInterval(60)).addingTimeInterval(-30)
        held = (set.accessToken, until)
        let life = Int(until.timeIntervalSince(now).rounded(.down))
        if let sealer, let expiresAt = set.expiresAt, life > 0 {
            let value: ZitadelJSON = [
                "Token": .string(set.accessToken.reveal()),
                "Expires": .string(expiresAt.formatted(Date.ISO8601FormatStyle(includingFractionalSeconds: true))),
            ]
            try await services.cache.put(key, try sealer.seal("service-token", value.text()), lifeSeconds: life)
            if revocations.has(set.accessToken.reveal()) {
                await ZitadelRevocations.forget(services, sealer, key, set.accessToken.reveal())
            }
        }
        return set.accessToken
    }
}

/// Waits for a fetch that other callers share. A cancelled caller stops its own wait with a
/// `CancellationError`, and the fetch goes on for the others.
private func awaitShared(_ work: Task<ZitadelAccessToken, any Error>) async throws -> ZitadelAccessToken {
    let wait = SharedWait()
    return try await withTaskCancellationHandler {
        try await withCheckedThrowingContinuation {
            (continuation: CheckedContinuation<ZitadelAccessToken, any Error>) in
            wait.install(continuation)
            Task { wait.finish(await work.result) }
        }
    } onCancel: {
        wait.cancel()
    }
}

private final class SharedWait: @unchecked Sendable {
    private let lock = NSLock()
    private var continuation: CheckedContinuation<ZitadelAccessToken, any Error>?
    private var cancelled = false

    func install(_ next: CheckedContinuation<ZitadelAccessToken, any Error>) {
        let stop = lock.withLock { () -> Bool in
            if !cancelled { continuation = next }
            return cancelled
        }
        if stop { next.resume(throwing: CancellationError()) }
    }

    func finish(_ result: Result<ZitadelAccessToken, any Error>) { resume(result) }

    func cancel() {
        lock.withLock { cancelled = true }
        resume(.failure(CancellationError()))
    }

    private func resume(_ result: Result<ZitadelAccessToken, any Error>) {
        let next = lock.withLock { () -> CheckedContinuation<ZitadelAccessToken, any Error>? in
            defer { continuation = nil }
            return continuation
        }
        next?.resume(with: result)
    }
}

/// An `accessTokenFor` refusal that still carries the session, which holds the rotated
/// refresh token. Save the session, then treat it as `tokenInvalid`.
public struct ZitadelResourceTokenError: Error, Sendable, CustomStringConvertible {
    public let session: ZitadelUserSession
    public var error: ZitadelAuthError { ZitadelAuthError(.tokenInvalid) }
    public var description: String { error.description }
}

private struct SessionTokenSource: ZitadelTokenSource {
    let session: ZitadelUserSession
    let proof: (any ZitadelProofSender)?
    func token() async throws -> ZitadelAccessToken { session.tokens.accessToken }
}

/// Tokens for the application, a service account or a signed-in user.
public final class ZitadelTokens: @unchecked Sendable {
    private let client: ZitadelTokenClient
    private let services: ZitadelServices
    private let sealer: ZitadelSealer?
    private let clientId: String
    private let renewer: ZitadelTokenRenewer
    private let replacesAccessToken: Bool
    private let issuer: String?
    private let proof: (any ZitadelProofSender)?
    private let loginURL: (@Sendable (ZitadelResourceUrl) -> String?)?
    private let projectScopes: (@Sendable ([ZitadelProjectId]) -> [ZitadelScope])?
    private let lock = NSLock()
    private var sources: [String: ZitadelServiceTokenSource] = [:]
    private var sourceOrder: [String] = []
    private let maxSources = 100
    private let revocations = ZitadelRevocations()

    public init(
        client: ZitadelTokenClient, services: ZitadelServices, sealer: ZitadelSealer? = nil, clientId: String,
        renewer: ZitadelTokenRenewer? = nil, replacesAccessToken: Bool = false, issuer: String? = nil,
        proof: (any ZitadelProofSender)? = nil, loginURL: (@Sendable (ZitadelResourceUrl) -> String?)? = nil,
        projectScopes: (@Sendable ([ZitadelProjectId]) -> [ZitadelScope])? = nil
    ) throws {
        self.client = client
        self.services = services
        self.sealer = sealer
        self.clientId = clientId
        let own =
            try sealer
            ?? ZitadelSealer([ZitadelSecret(Base64URL.encode(ZitadelSystemRandom().bytes(32)))])
        self.renewer = renewer ?? ZitadelTokenRenewer(client: client, sealer: own, services: services)
        self.replacesAccessToken = replacesAccessToken
        self.issuer = issuer
        self.proof = proof
        self.loginURL = loginURL
        self.projectScopes = projectScopes
    }

    private func wanted(_ scopes: [ZitadelScope], _ resource: ZitadelResourceUrl?, _ projects: [ZitadelProjectId])
        -> ([ZitadelScope], [ZitadelResourceUrl])
    {
        let own = projects.isEmpty ? [] : projectScopes?(projects) ?? []
        return (scopes + own, resource.map { [$0] } ?? [])
    }

    private func source(_ key: String, _ make: () -> ZitadelServiceTokenSource) -> ZitadelServiceTokenSource {
        lock.withLock {
            if let found = sources[key] { return found }
            if sources.count >= maxSources, !sourceOrder.isEmpty {
                sources[sourceOrder.removeFirst()] = nil
            }
            let made = make()
            sources[key] = made
            sourceOrder.append(key)
            return made
        }
    }

    private func key(_ scopes: [ZitadelScope], _ resources: [ZitadelResourceUrl]) -> String {
        "\(scopes.map(\.value).joined(separator: " "))|\(resources.map(\.value).joined(separator: " "))"
    }

    public func service(
        scopes: [ZitadelScope] = [], resource: ZitadelResourceUrl? = nil, projects: [ZitadelProjectId] = [],
        credential: (any ZitadelCredential)? = nil
    ) -> any ZitadelTokenSource {
        let (scopes, resources) = wanted(scopes, resource, projects)
        if let credential {
            return ZitadelServiceTokenSource(
                client: client.withCredential(credential), services: services, scopes: scopes, resources: resources,
                proof: proof, revocations: revocations)
        }
        return source(key(scopes, resources)) {
            ZitadelServiceTokenSource(
                client: client, services: services, sealer: sealer, scopes: scopes, resources: resources,
                id: [issuer ?? "", clientId].joined(separator: "\n"), proof: proof, revocations: revocations)
        }
    }

    public func assertion(
        subject: String, signer: any ZitadelSigner, scopes: [ZitadelScope] = [],
        resource: ZitadelResourceUrl? = nil, projects: [ZitadelProjectId] = []
    ) throws -> any ZitadelTokenSource {
        guard !subject.isEmpty, let issuer else { throw ZitadelAuthError.config("assertion") }
        let (scopes, resources) = wanted(scopes, resource, projects)
        let grant = ZitadelAssertionGrant(
            signer: signer, subject: subject, audience: issuer, scopes: scopes, clock: services.clock)
        let key = try signer.publicKey()
        let id = [
            "assertion:\(subject)", key.keyId?.value ?? "", try ZitadelThumbprint.of(key), issuer, clientId,
        ].joined(separator: "\n")
        return source("\(id)|\(self.key(scopes, resources))") {
            ZitadelServiceTokenSource(
                client: client, services: services, sealer: sealer, scopes: scopes, resources: resources,
                grant: grant, id: id, proof: proof, revocations: revocations)
        }
    }

    /// Gets a token of the signed-in user for an API that the login asked for. Save the
    /// session that it returns, because the refresh token may have changed.
    public func accessTokenFor(_ session: ZitadelUserSession, resource: ZitadelResourceUrl) async throws
        -> ZitadelUserSession
    {
        let held = session.resourceTokens[resource]
        guard held != nil || session.requestedResources[resource] != nil else {
            throw ZitadelAuthError.config("resource")
        }
        let soon = services.clock.now().addingTimeInterval(30)
        if let held, held.expiresAt.map({ $0 > soon }) ?? true { return session }
        guard let refresh = session.tokens.refreshToken else { throw ZitadelAuthError(.loginRequired) }
        let set: ZitadelTokenSet
        do {
            set = try await renewer.renew(session.tokens, resource: resource)
        } catch let error as ZitadelAuthError
            where !replacesAccessToken && error.code == .serverRefused && error.serverError == "invalid_target"
        {
            // Such a server grants each API with a login of its own.
            throw ZitadelAuthError(.loginRequired, loginURL: loginURL?(resource), cause: error)
        }
        // A rotated refresh token replaces the old one, which no longer works. ZITADEL v4
        // also cancels the old access token, also when the new one is refused below.
        var next = session
        if replacesAccessToken {
            next.tokens.accessToken = set.accessToken
            next.tokens.expiresAt = set.expiresAt
        }
        next.tokens.refreshToken = set.refreshToken ?? refresh
        // ZITADEL v4 ignores the resource and names the project instead.
        let project = session.requestedResources[resource] ?? nil
        let audience = replacesAccessToken ? project ?? resource.value : resource.value
        guard names(set.accessToken.reveal(), audience) else { throw ZitadelResourceTokenError(session: next) }
        var token = set
        token.refreshToken = nil
        token.idToken = nil
        if token.scopes.isEmpty { token.scopes = held?.scopes ?? [] }
        next.resourceTokens[resource] = token
        return next
    }

    public func session(_ session: ZitadelUserSession) -> any ZitadelTokenSource {
        SessionTokenSource(session: session, proof: proof)
    }

    /// Cancels a token (RFC 7009). No source gives it again, and it is removed from the cache.
    public func revoke(_ token: ZitadelSecret) async throws {
        let answer: Result<Void, any Error>
        do {
            try await client.revoke(token)
            answer = .success(())
        } catch {
            answer = .failure(error)
        }
        let revoked = token.reveal()
        let keys = revocations.revoke(revoked)
        if let sealer {
            for key in keys { await ZitadelRevocations.forget(services, sealer, key, revoked) }
        }
        try answer.get()
    }
}

/// Whether the token names the audience. An opaque token cannot be read here.
private func names(_ token: String, _ audience: String) -> Bool {
    let parts = token.split(separator: ".", omittingEmptySubsequences: false)
    guard parts.count > 2, let data = Base64URL.decode(String(parts[1])), let claims = try? ZitadelJSON.parse(data)
    else { return true }
    let aud = claims["aud"]
    return (aud?.array ?? (aud.map { [$0] } ?? [])).contains(.string(audience))
}
