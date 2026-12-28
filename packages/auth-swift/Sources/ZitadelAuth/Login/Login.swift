import Foundation

/// Runs after a login and can refuse it. It may not change who signed in or the tokens.
public protocol ZitadelLoginHook: Sendable {
    func afterLogin(_ session: ZitadelUserSession) async throws -> ZitadelUserSession
}

private let reserved = [
    "response_type", "client_id", "redirect_uri", "scope", "state", "nonce", "code_challenge", "code_challenge_method",
    "request",
]

/// The OIDC authorization code flow with PKCE.
public struct ZitadelLogin: Sendable {
    public struct Parts: Sendable {
        public var config: ZitadelAuthConfig
        public var services: ZitadelServices
        public var dialect: any ZitadelDialect
        public var tokenClient: ZitadelTokenClient
        public var sessions: ZitadelSessions?
        public var attempts: ZitadelAttemptCookie?
        public var metadata: ZitadelTokenClient.Metadata
        public var keys: @Sendable () async throws -> ZitadelKeySet
        public var algorithms: [any ZitadelAlgorithm]
        public var steps: [any ZitadelAuthorizeStep]
        public var hooks: [any ZitadelLoginHook]
        public var mfaAcrValues: [String]

        public init(
            config: ZitadelAuthConfig, services: ZitadelServices, dialect: any ZitadelDialect,
            tokenClient: ZitadelTokenClient, sessions: ZitadelSessions?, attempts: ZitadelAttemptCookie?,
            metadata: @escaping ZitadelTokenClient.Metadata,
            keys: @escaping @Sendable () async throws -> ZitadelKeySet,
            algorithms: [any ZitadelAlgorithm] = ZitadelStandardAlgorithms.all,
            steps: [any ZitadelAuthorizeStep] = [], hooks: [any ZitadelLoginHook] = [],
            mfaAcrValues: [String] = ["mfa"]
        ) {
            self.config = config
            self.services = services
            self.dialect = dialect
            self.tokenClient = tokenClient
            self.sessions = sessions
            self.attempts = attempts
            self.metadata = metadata
            self.keys = keys
            self.algorithms = algorithms
            self.steps = steps
            self.hooks = hooks
            self.mfaAcrValues = mfaAcrValues
        }
    }

    private let parts: Parts

    public init(_ parts: Parts) { self.parts = parts }

    /// Builds the redirect to ZITADEL. Give the request so that other tabs stay valid.
    public func start(
        _ options: ZitadelLoginStartOptions = ZitadelLoginStartOptions(), request: ZitadelHttpRequest? = nil
    ) async throws -> ZitadelRedirect {
        let redirectURL = try redirectURL()
        let attempts = try web().attempts
        parts.services.observe("login.start")
        let (location, attempt) = try await prepare(options, redirectURL: redirectURL)
        let previous = request.map(attempts.read) ?? []
        return ZitadelRedirect(location: location, cookies: [try attempts.write(previous + [attempt])])
    }

    func prepare(_ start: ZitadelLoginStartOptions, redirectURL: String) async throws -> (String, LoginAttempt) {
        let config = parts.config
        let metadata = try await parts.metadata()
        guard let endpoint = metadata.authorizationEndpoint.flatMap(ZitadelURL.init), let clientId = config.clientId
        else { throw ZitadelAuthError(.serverRefused) }
        // The projects of the resources that this login asks for.
        guard start.projects.keys.allSatisfy(start.resources.contains) else {
            throw ZitadelAuthError.config("projects")
        }
        let projects = start.resources.compactMap { start.projects[$0] }
        // The configured scopes replace the default, `offline_access`.
        var scopes = ["openid"] + (config.scopes.isEmpty ? ["offline_access"] : config.scopes.map(\.value))
        scopes += start.scopes.map(\.value)
        scopes += parts.dialect.scopes(team: start.team, idpHint: start.idpHint, projects: projects).map(\.value)
        var seen = Set<String>()
        var request = ZitadelAuthorizeRequest(params: [
            ("response_type", "code"), ("client_id", clientId.value), ("redirect_uri", redirectURL),
            ("scope", scopes.filter { seen.insert($0).inserted }.joined(separator: " ")),
        ])
        for (name, value) in [
            ("login_hint", start.loginHint), ("ui_locales", start.uiLocales.joined(separator: " ")),
            ("prompt", start.prompt?.rawValue),
        ] {
            if let value, !value.isEmpty { request.set(name, value) }
        }
        for step in try steps(start) { request = try await step.prepare(request) }
        let kept = reserved.map { name in request.params.filter { $0.0 == name }.map(\.1) }
        for step in parts.steps { request = try await step.prepare(request) }
        guard reserved.map({ name in request.params.filter { $0.0 == name }.map(\.1) }) == kept else {
            throw ZitadelAuthError.config("authorizeSteps")
        }
        let location = endpoint.addingQuery(request.params).description
        var projectNames: [String: String] = [:]
        for (resource, project) in start.projects { projectNames[resource.value] = project.value }
        let attempt = LoginAttempt(
            state: request.state ?? "", nonce: request.nonce ?? "", verifier: request.verifier ?? "",
            returnTo: ZitadelReturnTo.resolve(
                start.returnTo, redirectURL: redirectURL, fallback: config.defaultReturnTo),
            createdAt: parts.services.seconds, team: start.team?.value, assurance: start.assurance,
            resources: start.resources.map(\.value),
            scopes: (request.value("scope") ?? "").split(separator: " ").map(String.init), projects: projectNames)
        return (location, attempt)
    }

    /// Handles the callback: checks it, exchanges the code and saves the session.
    public func finish(_ request: ZitadelHttpRequest) async throws -> ZitadelLoginResult {
        parts.services.observe("login.callback")
        let redirectURL = try redirectURL()
        let (sessions, attempts) = try web()
        let params = request.address?.queryItems ?? []
        let list = attempts.read(request)
        let state = params.first { $0.0 == "state" }?.1
        guard let index = list.firstIndex(where: { $0.state == state }) else {
            throw ZitadelAuthError(.callbackInvalid)
        }
        let attempt = list[index]
        let session = try await accept(params, attempt, redirectURL: redirectURL)
        let cookies = try await sessions.save(session)
        var rest = list
        rest.remove(at: index)
        return ZitadelLoginResult(
            session: session, cookies: cookies + [try attempts.write(rest)],
            returnTo: ZitadelReturnTo.resolve(
                attempt.returnTo, redirectURL: redirectURL, fallback: parts.config.defaultReturnTo))
    }

    func accept(_ params: [(String, String)], _ attempt: LoginAttempt, redirectURL: String) async throws
        -> ZitadelUserSession
    {
        let metadata = try await parts.metadata()
        var answer = ZitadelAuthorizeAnswer(
            params: params, state: attempt.state, nonce: attempt.nonce, verifier: attempt.verifier,
            issuer: metadata.issuer, issuerRequired: metadata.authorizationResponseIssParameterSupported)
        for step in try steps(ZitadelLoginStartOptions()) + parts.steps { answer = try await step.accept(answer) }
        if let refused = params.first(where: { $0.0 == "error" })?.1 {
            throw ZitadelAuthError(
                .loginRefused, serverError: refused,
                serverDescription: params.first { $0.0 == "error_description" }?.1)
        }
        guard let code = params.first(where: { $0.0 == "code" })?.1, !code.isEmpty else {
            throw ZitadelAuthError(.callbackInvalid)
        }
        let once = "zitadel:attempt:\(sha256URL(attempt.state))"
        guard try await parts.services.cache.addIfAbsent(once, lifeSeconds: attemptSeconds) else {
            throw ZitadelAuthError(.callbackInvalid)
        }
        var set: ZitadelTokenSet
        do {
            set = try await parts.tokenClient.request(
                ZitadelCodeGrant(
                    code: code, verifier: attempt.verifier, redirectURL: redirectURL,
                    resources: try (attempt.resources ?? []).map(ZitadelResourceUrl.init)))
        } catch {
            // A refused code must not hold a place in the cache, which anybody can
            // fill with made-up answers. The entry ends after a second.
            try? await parts.services.cache.put(once, "", lifeSeconds: 1)
            throw error
        }
        if set.scopes.isEmpty { set.scopes = try (attempt.scopes ?? []).map(ZitadelScope.init) }
        var session = try await newSession(set, nonce: attempt.nonce)
        try checkAsked(session, attempt)
        // Only these can get an own token later.
        for name in attempt.resources ?? [] {
            session.requestedResources.updateValue(attempt.projects?[name], forKey: try ZitadelResourceUrl(name))
        }
        for hook in parts.hooks { session = try await run(hook, session) }
        return session
    }

    private func web() throws -> (sessions: ZitadelSessions, attempts: ZitadelAttemptCookie) {
        guard let sessions = parts.sessions, let attempts = parts.attempts else {
            throw ZitadelAuthError.config("secrets")
        }
        return (sessions, attempts)
    }

    private func newSession(_ set: ZitadelTokenSet, nonce: String) async throws -> ZitadelUserSession {
        guard let idToken = set.idToken else { throw ZitadelAuthError(.tokenInvalid) }
        let metadata = try await parts.metadata()
        let keys = try await parts.keys()
        let services = parts.services
        let claims = try await ZitadelJwt(
            algorithms: parts.algorithms, clock: services.clock, leewaySeconds: parts.config.leewaySeconds
        ).verify(
            idToken.reveal(), keys: { try await keys.keys($0) },
            expecting: ZitadelJwt.Expectation(
                issuer: metadata.issuer, audiences: [parts.config.clientId?.value ?? ""]))
        // `azp` names the client that the token was made for.
        let foreign = claims["azp"].map { !sameText($0.string, parts.config.clientId?.value) } ?? false
        guard claims["nonce"]?.string == nonce, !foreign else {
            throw ZitadelAuthError(.tokenInvalid)
        }
        let principal = try parts.dialect.principal(claims, token: nil)
        var kept = claims
        for name in ["nonce", "at_hash", "c_hash", "exp", "iat"] { kept[name] = nil }
        let now = services.clock.now()
        return ZitadelUserSession(
            id: try ZitadelSessionId(randomValue(services.random)), userId: principal.id,
            serverSessionId: try claims["sid"]?.string.map(ZitadelServerSessionId.init), team: principal.team,
            authTime: principal.authTime, acr: principal.acr, amr: principal.amr, actor: principal.actor,
            claims: kept, tokens: set, createdAt: now, lastUsed: now, clock: services.clock)
    }

    private func checkAsked(_ session: ZitadelUserSession, _ attempt: LoginAttempt) throws {
        if let team = attempt.team, session.team?.value != team { throw ZitadelAuthError(.loginRefused) }
        if let assurance = attempt.assurance,
            !assurance.isMet(
                acr: session.acr, amr: session.amr, authTime: session.authTime, now: parts.services.clock.now(),
                leewaySeconds: parts.config.leewaySeconds, mfaAcrValues: parts.mfaAcrValues)
        {
            throw ZitadelAuthError(.assuranceRequired)
        }
    }

    private func steps(_ start: ZitadelLoginStartOptions) throws -> [any ZitadelAuthorizeStep] {
        let random = parts.services.random
        var out: [any ZitadelAuthorizeStep] = [ZitadelStateStep(random), ZitadelPkceStep(random), ZitadelIssuerStep()]
        if !start.resources.isEmpty { out.append(ZitadelResourceStep(start.resources)) }
        if let assurance = start.assurance {
            out.append(try ZitadelAssuranceStep(assurance, mfaAcrValues: parts.mfaAcrValues))
        }
        return out
    }

    private func redirectURL() throws -> String {
        guard let url = parts.config.redirectURL else { throw ZitadelAuthError.config("redirectUrl") }
        return url
    }

    private func run(_ hook: any ZitadelLoginHook, _ session: ZitadelUserSession) async throws -> ZitadelUserSession {
        let next: ZitadelUserSession
        do {
            next = try await hook.afterLogin(session)
        } catch let error as ZitadelAuthError where error.code == .loginRefused {
            throw error
        } catch {
            throw ZitadelAuthError(.loginRefused, cause: error)
        }
        guard next.userId == session.userId, next.serverSessionId == session.serverSessionId,
            next.tokens.accessToken === session.tokens.accessToken
        else { throw ZitadelAuthError.config("loginHooks") }
        return next
    }
}
