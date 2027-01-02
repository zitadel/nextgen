import Foundation

private actor KeyHolder {
    private(set) var current: (url: String, set: ZitadelKeySet)?

    /// The keys that there are stay in use while the metadata cannot be read, and until a new
    /// address has returned a usable set.
    func follow(
        _ metadata: @Sendable () async throws -> ZitadelServerMetadata, _ services: ZitadelServices
    ) async throws -> ZitadelKeySet {
        let url: String?
        do {
            url = try await metadata().keysURL
        } catch {
            let refused = (error as? ZitadelAuthError).map { $0.code != .serverUnavailable } ?? false
            guard let current, !refused else { throw error }
            return current.set
        }
        guard let url else { throw ZitadelAuthError(.serverRefused) }
        return await keys(url, services)
    }

    private func keys(_ url: String, _ services: ZitadelServices) async -> ZitadelKeySet {
        if let current, current.url == url { return current.set }
        let made = ZitadelKeySet(url: url, services: services)
        if let old = current?.set { await made.takeOver(old) }
        // Another call can have made the set while this one waited.
        if let current, current.url == url { return current.set }
        current = (url, made)
        return made
    }
}

final class NamedVerifiers: @unchecked Sendable {
    private let lock = NSLock()
    private var found: [Data: any ZitadelTokenVerifier] = [:]

    func verifier(_ issuer: String, _ make: () -> any ZitadelTokenVerifier) -> any ZitadelTokenVerifier {
        lock.withLock {
            let key = Data(issuer.utf8)
            if let known = found[key] { return known }
            let made = make()
            found[key] = made
            return made
        }
    }
}

/// The entry point of the library.
public final class ZitadelAuth: Sendable {
    public let config: ZitadelAuthConfig
    public let options: ZitadelAuthOptions
    public let services: ZitadelServices
    public let dialect: any ZitadelDialect
    public let credential: any ZitadelCredential
    public let tokenClient: ZitadelTokenClient
    public let tokens: ZitadelTokens
    public let tokenVerifier: any ZitadelTokenVerifier
    public let permissions: ZitadelPermissions
    public let guards: ZitadelGuards

    private let metadataSource: ZitadelTokenClient.Metadata
    private let keySource: @Sendable () async throws -> @Sendable (String?) async throws -> [ZitadelPublicKey]
    private let keySet: @Sendable () async throws -> ZitadelKeySet
    private let namedVerifier: @Sendable (ZitadelIssuer) -> any ZitadelTokenVerifier
    private let webSessions: ZitadelSessions?
    private let webLogin: ZitadelLogin?
    private let webLogout: ZitadelLogout?
    private let loopbackLogin: ZitadelLogin
    private let storedIndex: (any ZitadelSessionIndex)?

    public var issuer: ZitadelIssuer { config.issuer }
    public var cache: any ZitadelCache { services.cache }
    public var clock: any ZitadelClock { services.clock }

    public init(_ config: ZitadelAuthConfig, options: ZitadelAuthOptions = ZitadelAuthOptions()) throws {
        try config.check()
        for origin in options.consentOrigins {
            guard let link = ZitadelURL(origin), link.scheme == "https", link.userInfo == nil, link.path == "/",
                link.query == nil, link.fragment == nil
            else { throw ZitadelAuthError.config("consentOrigins") }
        }
        if config.clientSecret != nil, options.credential != nil {
            throw ZitadelAuthError.config("clientSecret, credential")
        }
        let replaced = try Parts(config, options)
        let services = replaced.services
        if let metadata = options.serverMetadata {
            guard sameText(metadata.issuer, config.issuer.value), isSecureURL(metadata.tokenEndpoint),
                metadata.keysURL != nil || options.signingKeys != nil
            else { throw ZitadelAuthError.config("serverMetadata") }
        }
        try checkReceivers(options.logoutReceivers ?? [:])
        let dialect = replaced.dialect
        let credential = replaced.credential
        let discovery = ZitadelDiscovery(services)
        let given = options.serverMetadata
        let issuer = config.issuer.value
        let metadata: ZitadelTokenClient.Metadata = {
            if let given { return given }
            return try await discovery.discover(issuer)
        }
        let holder = KeyHolder()
        let keySet: @Sendable () async throws -> ZitadelKeySet = {
            try await holder.follow(metadata, services)
        }
        let signingKeys = options.signingKeys
        let keySource: @Sendable () async throws -> @Sendable (String?) async throws -> [ZitadelPublicKey] = {
            if let signingKeys { return { _ in signingKeys } }
            let set = try await keySet()
            return { try await set.keys($0) }
        }
        var proofSender = options.proofSender
        if let signer = options.dpop {
            guard proofSender == nil else { throw ZitadelAuthError.config("proofSender") }
            proofSender = try ZitadelDPoPSender(signer, clock: services.clock)
        }
        var client = ZitadelTokenClient(
            metadata: metadata, credential: credential, services: services, clientId: config.clientId)
        if let sender = proofSender as? ZitadelDPoPSender { client = client.withDpop(sender) }
        let sealer = try config.secrets.map { try ZitadelSealer($0) }
        let renewer = sealer.map { ZitadelTokenRenewer(client: client, sealer: $0, services: services) }
        let redirectURL = config.redirectURL
        let hostedMode = config.isHosted
        let tokens = try ZitadelTokens(
            client: client, services: services, sealer: sealer, clientId: replaced.clientId.value, renewer: renewer,
            replacesAccessToken: dialect is ZitadelV4Dialect, issuer: issuer, proof: proofSender,
            loginURL: { resource in
                guard let redirectURL, !hostedMode, let base = ZitadelURL(redirectURL) else { return nil }
                return
                    "\(base.origin)\(directory(base.path))login?\(ZitadelForm.encode([("resource", resource.value)]))"
            },
            projectScopes: { dialect.scopes(team: nil, idpHint: nil, projects: $0) })
        let verifier: any ZitadelTokenVerifier =
            options.tokenVerifier
            ?? ZitadelTokenFormVerifier(
                local: ZitadelLocalVerifier(
                    keys: keySource, dialect: dialect, clock: services.clock, leewaySeconds: config.leewaySeconds,
                    algorithms: options.algorithms),
                remote: ZitadelRemoteVerifier(client, services: services, dialect: dialect))
        let permissions = ZitadelPermissions(
            (options.decider.map { [$0] } ?? []) + [ZitadelRoleDecider(), ZitadelScopeDecider()])

        var sessions: ZitadelSessions?
        var login: ZitadelLogin?
        var logout: ZitadelLogout?
        var index: (any ZitadelSessionIndex)?
        let parts = ZitadelLoginParts(
            config: config, services: services, dialect: dialect, tokenClient: client, sessions: nil, attempts: nil,
            metadata: metadata, keys: keySet, algorithms: options.algorithms, steps: options.authorizeSteps,
            hooks: options.loginHooks, mfaAcrValues: options.mfaAcrValues)

        var hosted = options.sessionSource as? ZitadelHostedSession
        if options.sessionSource == nil, config.isHosted, let project = config.projectId,
            let secret = config.projectSecret
        {
            hosted = ZitadelHostedSession(
                projectId: project, projectSecret: secret, http: services.http, clock: services.clock,
                perRequestOrigin: redirectURL == nil, trustForwardedHeaders: config.trustForwardedHeaders,
                timeout: config.proxyTimeout)
        }
        if var source = hosted {
            // In hosted mode the login runs in the web components, so there is no OIDC
            // login and no sealed state.
            source = source.forServer(issuer, insecure: redirectURL?.hasPrefix("http:") == true)
            let found = ZitadelSessions(
                source: source, clock: services.clock,
                loginURL: { team, origin in
                    var signIn = config.signIn
                    signIn.teamId = team?.value
                    guard let page = ZitadelURL("http://app.invalid/"),
                        let base = redirectURL.flatMap({ ZitadelURL($0)?.origin }) ?? origin
                    else { return nil }
                    return base + loginPageURL(config.loginPath, page, signIn)
                })
            sessions = found
            logout = ZitadelLogout(
                ZitadelLogoutParts(
                    config: config, services: services, metadata: metadata, keys: keySet, sessions: found,
                    tokenClient: client, algorithms: options.algorithms))
        } else if let sealer, let lifetime = config.lifetime, let redirectURL {
            let secure = redirectURL.hasPrefix("https:")
            let source =
                options.sessionSource
                ?? ZitadelCookieSession(sealer: sealer, lifetime: lifetime, clock: services.clock, secure: secure)
            index = (source as? ZitadelStoredSession)?.index
            let found = ZitadelSessions(
                source: source, renewer: renewer, clock: services.clock,
                loginURL: { team, _ in
                    guard let base = ZitadelURL(redirectURL) else { return nil }
                    let query = team.map { "?\(ZitadelForm.encode([("team", $0.value)]))" } ?? ""
                    return "\(base.origin)\(directory(base.path))login\(query)"
                },
                locker: services.locker, timeout: services.timeout)
            sessions = found
            var web = parts
            web.sessions = found
            web.attempts = ZitadelAttemptCookie(sealer: sealer, clock: services.clock, secure: secure)
            login = ZitadelLogin(web)
            logout = ZitadelLogout(
                ZitadelLogoutParts(
                    config: config, services: services, metadata: metadata, keys: keySet, sessions: found,
                    tokenClient: client, sealer: sealer, index: index, algorithms: options.algorithms))
        }

        self.config = config
        self.options = options
        self.services = services
        self.dialect = dialect
        self.credential = credential
        tokenClient = client
        self.tokens = tokens
        tokenVerifier = verifier
        self.permissions = permissions
        metadataSource = metadata
        self.keySource = keySource
        self.keySet = keySet
        // Another issuer has its own keys, and never gets the credential of this application.
        let named = NamedVerifiers()
        let custom = options.tokenVerifier != nil
        let leeway = config.leewaySeconds
        let algorithms = options.algorithms
        namedVerifier = { other in
            guard !sameText(other.value, config.issuer.value), !custom else { return verifier }
            return named.verifier(other.value) {
                let holder = KeyHolder()
                return ZitadelLocalVerifier(
                    keys: {
                        let set = try await holder.follow(
                            { try await discovery.discover(other.value) }, services)
                        return { try await set.keys($0) }
                    },
                    dialect: dialect, clock: services.clock, leewaySeconds: leeway, algorithms: algorithms)
            }
        }
        webSessions = sessions
        webLogin = login
        webLogout = logout
        loopbackLogin = login ?? ZitadelLogin(parts)
        storedIndex = index
        guards = try ZitadelGuards(
            ZitadelGuardParts(
                sessions: sessions, dialect: dialect, login: login, verifier: verifier, permissions: permissions,
                clock: services.clock, leewaySeconds: config.leewaySeconds, mfaAcrValues: options.mfaAcrValues,
                loginPath: hosted == nil ? nil : config.loginPath,
                signIn: hosted == nil ? ZitadelSignInOptions() : config.signIn, observer: services.observer))
    }

    public func metadata() async throws -> ZitadelServerMetadata { try await metadataSource() }

    /// Reads the metadata and the keys ahead of the first request.
    public func ready() async throws {
        // The hosted mode has no metadata or keys to read.
        if config.isHosted { return }
        _ = try await metadataSource()
        _ = try await keySource()(nil)
    }

    public var sessions: ZitadelSessions {
        get throws {
            guard let webSessions else { throw ZitadelAuthError.config("redirectUrl") }
            return webSessions
        }
    }

    /// Without web settings it serves a loopback login only.
    public var login: ZitadelLogin { loopbackLogin }

    public var logout: ZitadelLogout {
        get throws {
            guard let webLogout else { throw ZitadelAuthError.config("redirectUrl") }
            return webLogout
        }
    }

    public func me(_ session: ZitadelUserSession?) -> ZitadelMe? { webSessions?.hosted?.me(session) }

    public var defaultGuard: any ZitadelGuardInterface { options.defaultGuard ?? guards.plainLogin() }

    public var serviceTokenSource: @Sendable () throws -> any ZitadelTokenSource {
        { [tokens] in try tokens.service() }
    }

    /// The login, logout and, in hosted mode, proxy routes.
    public func routes() throws -> ZitadelRouteHandler {
        let sessions = try sessions
        let logout = try logout
        var receivers = options.logoutReceivers ?? [:]
        if options.logoutReceivers == nil, storedIndex != nil {
            receivers["backchannel-logout"] = try logout.backChannel()
        }
        var proxy: ZitadelHostedProxy?
        if let hosted = sessions.hosted {
            proxy = try ZitadelHostedProxy(
                hosted: hosted, server: issuer.value, app: config.redirectURL, loginPath: config.loginPath,
                clientAddress: options.clientAddress)
        }
        return try ZitadelRouteHandler(
            redirectURL: config.redirectURL, login: webLogin, logout: logout, receivers: receivers, proxy: proxy,
            hosted: sessions.hosted)
    }

    public func middleware() throws -> ZitadelSessionMiddleware {
        ZitadelSessionMiddleware(try sessions, dialect: dialect, owner: guards.parts.owner)
    }

    public func clientAddress(_ request: ZitadelHttpRequest) -> String? {
        options.clientAddress?(request) ?? request.peerAddress
    }

    public func resource(
        _ address: ZitadelResourceUrl,
        options resource: ZitadelProtectedResourceOptions = ZitadelProtectedResourceOptions(),
        issuer: ZitadelIssuer? = nil, verifier: (any ZitadelTokenVerifier)? = nil
    ) throws -> ZitadelProtectedResource {
        try ZitadelProtectedResource(
            address, issuer: issuer ?? config.issuer, verifier: verifier ?? namedVerifier(issuer ?? config.issuer),
            options: resource, owner: guards.parts.owner, permissions: permissions)
    }

    /// Whether the caller has a role or a scope, or may do an action. `decide` gives the
    /// whole answer.
    public func can(
        _ principal: ZitadelPrincipal, _ subject: ZitadelSubject, object: ZitadelObjectRef? = nil,
        team: ZitadelTeamId? = nil
    ) async throws -> Bool {
        try await decide(principal, subject, object: object, team: team).allowed
    }

    /// Asks one question about a role, a scope or an action.
    public func decide(
        _ principal: ZitadelPrincipal, _ subject: ZitadelSubject, object: ZitadelObjectRef? = nil,
        team: ZitadelTeamId? = nil
    ) async throws -> ZitadelAnswer {
        let answers = try await permissions.decide([
            ZitadelQuestion(principal: principal, subject: subject, object: object, team: team)
        ])
        return answers.first ?? ZitadelAnswer(allowed: false, reason: "no answer")
    }

    /// Whether the answer is yes for every object; true for no object. `decideAll` gives each answer.
    public func canAll(
        _ principal: ZitadelPrincipal, _ subject: ZitadelSubject, objects: [ZitadelObjectRef]
    ) async throws -> Bool {
        try await decideAll(principal, subject, objects: objects).allSatisfy(\.allowed)
    }

    public func decideAll(
        _ principal: ZitadelPrincipal, _ subject: ZitadelSubject, objects: [ZitadelObjectRef]
    ) async throws -> [ZitadelAnswer] {
        try await permissions.decide(
            objects.map { ZitadelQuestion(principal: principal, subject: subject, object: $0) })
    }

    public func canAnswer(_ kind: ZitadelSubject.Kind) -> Bool { permissions.canAnswer(kind) }
}

private func directory(_ path: String) -> String {
    String(path[...(path.lastIndex(of: "/") ?? path.startIndex)])
}
