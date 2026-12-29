import Foundation

/// Where a session came from. It is kept beside the value and travels with its copies.
final class SessionStorageState: @unchecked Sendable {
    var stored = false
    var chunks = 0
    var origin: String?
}

/// A signed-in user and the tokens of the login.
public struct ZitadelUserSession: Sendable, CustomStringConvertible, CustomReflectable {
    public var id: ZitadelSessionId
    public var userId: ZitadelUserId
    public var serverSessionId: ZitadelServerSessionId?
    public var team: ZitadelTeamId?
    public var authTime: Date?
    public var acr: String?
    public var amr: [String]
    public var actor: ZitadelUserId?
    public var claims: ZitadelClaims
    public var identifier: String?
    public var identifierProperty: String?
    public var display: String?
    public var tokens: ZitadelTokenSet
    public var resourceTokens: [ZitadelResourceUrl: ZitadelTokenSet]
    /// The APIs that the login asked for, with their ZITADEL v4 project.
    public var requestedResources: [ZitadelResourceUrl: String?]
    public var createdAt: Date
    public var lastUsed: Date

    var clock: any ZitadelClock
    var unavailable: ZitadelAuthError?
    var storage = SessionStorageState()

    public init(
        id: ZitadelSessionId, userId: ZitadelUserId, serverSessionId: ZitadelServerSessionId? = nil,
        team: ZitadelTeamId? = nil, authTime: Date? = nil, acr: String? = nil, amr: [String] = [],
        actor: ZitadelUserId? = nil, claims: ZitadelClaims = ZitadelClaims(), identifier: String? = nil,
        identifierProperty: String? = nil, display: String? = nil, tokens: ZitadelTokenSet,
        resourceTokens: [ZitadelResourceUrl: ZitadelTokenSet] = [:],
        requestedResources: [ZitadelResourceUrl: String?] = [:], createdAt: Date, lastUsed: Date,
        clock: any ZitadelClock = ZitadelSystemClock()
    ) {
        self.id = id
        self.userId = userId
        self.serverSessionId = serverSessionId
        self.team = team
        self.authTime = authTime
        self.acr = acr
        self.amr = amr
        self.actor = actor
        self.claims = claims
        self.identifier = identifier
        self.identifierProperty = identifierProperty
        self.display = display
        self.tokens = tokens
        self.resourceTokens = resourceTokens
        self.requestedResources = requestedResources
        self.createdAt = createdAt
        self.lastUsed = lastUsed
        self.clock = clock
    }

    /// The access token of the login, while it is valid.
    public func accessToken() throws -> ZitadelAccessToken { try token(tokens) }

    /// The token of an API, after `ZitadelTokens.accessTokenFor` got it.
    public func accessToken(for resource: ZitadelResourceUrl) throws -> ZitadelAccessToken {
        try token(resourceTokens[resource])
    }

    private func token(_ set: ZitadelTokenSet?) throws -> ZitadelAccessToken {
        guard let set else { throw ZitadelAuthError(.loginRequired) }
        if let expiresAt = set.expiresAt, expiresAt <= clock.now() {
            throw unavailable ?? ZitadelAuthError(.tryAgain)
        }
        return set.accessToken
    }

    public func principal(_ dialect: any ZitadelDialect) throws -> ZitadelPrincipal {
        var all = claims
        all["sub"] = .string(userId.value)
        all["sid"] = .string(serverSessionId?.value ?? id.value)
        // The ID token does not name the granted scopes. The token set does.
        if claims["scope"] == nil, !tokens.scopes.isEmpty {
            all["scope"] = .string(tokens.scopes.map(\.value).joined(separator: " "))
        }
        if let acr { all["acr"] = .string(acr) }
        if !amr.isEmpty { all["amr"] = ZitadelJSON(amr) }
        if let authTime { all["auth_time"] = Self.seconds(authTime) }
        if let actor { all["act"] = ["sub": .string(actor.value)] }
        let principal = try dialect.principal(all, token: tokens.accessToken)
        return team.map(principal.withTeam) ?? principal
    }

    public var json: ZitadelJSON {
        var out = ZitadelJSONObject([("id", .string(id.value)), ("userId", .string(userId.value))])
        if let team { out["team"] = .string(team.value) }
        return .object(out)
    }

    public var description: String { "session of \(userId)" }
    public var customMirror: Mirror { Mirror(self, children: ["id": id.value, "userId": userId.value]) }

    // MARK: - The sealed form, shared with the other libraries

    private static func seconds(_ date: Date) -> ZitadelJSON {
        ZitadelJSON(Int(min(max(date.timeIntervalSince1970.rounded(.down), -1e15), 1e15)))
    }

    func encoded() -> String {
        var out = ZitadelJSONObject([("id", .string(id.value)), ("user_id", .string(userId.value))])
        if let serverSessionId { out["server_session_id"] = .string(serverSessionId.value) }
        if let team { out["team"] = .string(team.value) }
        if let authTime { out["auth_time"] = Self.seconds(authTime) }
        if let acr { out["acr"] = .string(acr) }
        if !amr.isEmpty { out["amr"] = ZitadelJSON(amr) }
        if let actor { out["actor"] = .string(actor.value) }
        out["claims"] = .object(claims)
        out["tokens"] = .object(tokens.wire)
        var resources = ZitadelJSONObject()
        let names = Set(requestedResources.keys).union(resourceTokens.keys).sorted { $0.value < $1.value }
        for name in names {
            var entry = resourceTokens[name]?.wire ?? ZitadelJSONObject()
            if let project = requestedResources[name] ?? nil { entry["project"] = .string(project) }
            resources[name.value] = .object(entry)
        }
        if !resources.isEmpty { out["resources"] = .object(resources) }
        out["created_at"] = Self.seconds(createdAt)
        out["last_used"] = Self.seconds(lastUsed)
        return ZitadelJSON.object(out).text()
    }

    static func decode(_ source: String, clock: any ZitadelClock) -> ZitadelUserSession? {
        do {
            guard let wire = try ZitadelJSON.parse(source).object, let tokens = wire["tokens"]?.object,
                let created = wire["created_at"]?.number, let used = wire["last_used"]?.number
            else { return nil }
            func text(_ name: String) -> String? { wire[name]?.string }
            var resourceTokens: [ZitadelResourceUrl: ZitadelTokenSet] = [:]
            var requested: [ZitadelResourceUrl: String?] = [:]
            for (name, entry) in wire["resources"]?.object ?? ZitadelJSONObject() {
                guard let set = entry.object else { return nil }
                let url = try ZitadelResourceUrl(name)
                if set["access_token"] != nil { resourceTokens[url] = try ZitadelTokenSet(wire: set) }
                requested.updateValue(set["project"]?.string, forKey: url)
            }
            let authTime = wire["auth_time"]?.number ?? 0
            return ZitadelUserSession(
                id: try ZitadelSessionId(text("id") ?? ""), userId: try ZitadelUserId(text("user_id") ?? ""),
                serverSessionId: try text("server_session_id").map(ZitadelServerSessionId.init),
                team: try text("team").map(ZitadelTeamId.init),
                authTime: authTime != 0 ? Date(timeIntervalSince1970: authTime) : nil, acr: text("acr"),
                amr: wire["amr"]?.strings ?? [], actor: try text("actor").map(ZitadelUserId.init),
                claims: wire["claims"]?.object ?? ZitadelClaims(), identifier: text("identifier"),
                tokens: try ZitadelTokenSet(wire: tokens), resourceTokens: resourceTokens,
                requestedResources: requested, createdAt: Date(timeIntervalSince1970: created),
                lastUsed: Date(timeIntervalSince1970: used), clock: clock)
        } catch {
            return nil
        }
    }
}

/// Keeps sessions.
public protocol ZitadelUserSessionSource: Sendable {
    func load(_ request: ZitadelHttpRequest) async throws -> ZitadelUserSession?
    /// Returns `Set-Cookie` values.
    func save(_ session: ZitadelUserSession) async throws -> [String]
    func end(_ session: ZitadelUserSession) async throws -> [String]
}

public struct ZitadelOpenedSession: Sendable {
    public var session: ZitadelUserSession?
    public var cookies: [String]
    public init(session: ZitadelUserSession?, cookies: [String] = []) {
        self.session = session
        self.cookies = cookies
    }
}

/// Opens the session of a request and renews its tokens when they are about to expire.
public struct ZitadelSessions: Sendable {
    let identity = UUID()
    private let source: any ZitadelUserSessionSource
    private let renewer: ZitadelTokenRenewer?
    private let clock: any ZitadelClock
    private let loginURL: @Sendable (ZitadelTeamId?, String?) -> String?
    private let locker: any ZitadelLocker
    private let lease: Double

    public init(
        source: any ZitadelUserSessionSource, renewer: ZitadelTokenRenewer? = nil,
        clock: any ZitadelClock = ZitadelSystemClock(),
        loginURL: @escaping @Sendable (ZitadelTeamId?, String?) -> String? = { _, _ in nil },
        locker: any ZitadelLocker = ZitadelMemoryLocker(), timeout: Double = 10
    ) {
        self.source = source
        self.renewer = renewer
        self.clock = clock
        self.loginURL = loginURL
        self.locker = locker
        lease = timeout.rounded(.up) * 3
    }

    public var hosted: ZitadelHostedSession? { source as? ZitadelHostedSession }

    public func open(_ request: ZitadelHttpRequest) async throws -> ZitadelOpenedSession {
        // The hosted session needs no renewal, and says what to do with its cookie.
        if let hosted { return try await hosted.probe(request) }
        let session = try await source.load(request)
        guard let session else {
            return ZitadelOpenedSession(session: nil, cookies: try await endedCookies(request))
        }
        // Nothing can renew it, so the login ends with its token.
        guard !(session.tokens.refreshToken == nil && session.tokens.expiresAt.map { $0 <= clock.now() } == true)
        else { return ZitadelOpenedSession(session: nil) }
        if let stored = source as? ZitadelStoredSession, renewable(session) {
            return try await openStored(stored, session)
        }
        return try await touch(session, try await renew(session))
    }

    public func load(_ request: ZitadelHttpRequest) async throws -> ZitadelUserSession? {
        try await source.load(request)
    }

    private func endedCookies(_ request: ZitadelHttpRequest) async throws -> [String] {
        try await (source as? any ZitadelEndedSessionSource)?.endedCookies(request) ?? []
    }

    private func openStored(_ store: ZitadelStoredSession, _ session: ZitadelUserSession) async throws
        -> ZitadelOpenedSession
    {
        try Task.checkCancellation()
        // The refresh token works once, so the renewal and the save go on when the caller
        // stops waiting.
        let work = Task {
            try await locker.withLock("zitadel:session:\(session.id)", leaseSeconds: lease, waitSeconds: lease) {
                guard let current = try await store.read(session.id) else {
                    return ZitadelOpenedSession(session: nil)
                }
                return try await touch(current, try await renew(current))
            }
        }
        return try await work.value
    }

    private func touch(_ session: ZitadelUserSession, _ next: (ZitadelUserSession, changed: Bool?)) async throws
        -> ZitadelOpenedSession
    {
        // `nil`: the cookie stays as it is.
        guard let changed = next.changed else { return ZitadelOpenedSession(session: next.0) }
        var used = next.0
        let stale = clock.now().timeIntervalSince(used.lastUsed) >= 60
        if !changed, !stale { return ZitadelOpenedSession(session: session) }
        used.lastUsed = clock.now()
        return ZitadelOpenedSession(session: used, cookies: try await source.save(used))
    }

    private func renewable(_ session: ZitadelUserSession) -> Bool {
        guard session.tokens.refreshToken != nil, let expiresAt = session.tokens.expiresAt else { return false }
        return expiresAt.timeIntervalSince(clock.now()) <= 30
    }

    public func save(_ session: ZitadelUserSession) async throws -> [String] { try await source.save(session) }
    public func end(_ session: ZitadelUserSession) async throws -> [String] { try await source.end(session) }

    /// Returns the session when it has this team already. Else a login is needed.
    public func switchTeam(_ session: ZitadelUserSession, to team: ZitadelTeamId) throws -> ZitadelUserSession {
        try Task.checkCancellation()
        if session.team == team { return session }
        throw ZitadelAuthError(.loginRequired, loginURL: loginURL(team, session.storage.origin))
    }

    private func renew(_ session: ZitadelUserSession) async throws -> (ZitadelUserSession, changed: Bool?) {
        let now = clock.now()
        guard let renewer, let expiresAt = session.tokens.expiresAt, expiresAt.timeIntervalSince(now) <= 30 else {
            return (session, false)
        }
        var next = session
        guard session.tokens.refreshToken != nil else {
            if expiresAt > now { return (session, false) }
            next.unavailable = ZitadelAuthError(.loginRequired, loginURL: loginURL(session.team, nil))
            return (next, true)
        }
        do {
            next.tokens = try await renewer.renew(session.tokens)
            next.unavailable = nil
            return (next, true)
        } catch let error as ZitadelAuthError where error.code == .serverUnavailable {
            next.unavailable = error
            return (next, true)
        } catch let error as ZitadelAuthError where error.code == .renewalRefused {
            return try await refused(session, expiresAt, error)
        }
    }

    private func refused(_ session: ZitadelUserSession, _ expiresAt: Date, _ error: ZitadelAuthError) async throws
        -> (ZitadelUserSession, changed: Bool?)
    {
        if let store = source as? ZitadelStoredSession {
            if let other = try await store.read(session.id),
                other.tokens.refreshToken?.reveal() != session.tokens.refreshToken?.reveal()
            {
                return (other, nil)
            }
            _ = try await source.end(session)
            throw error
        }
        // Another server can have renewed the same cookie, so the cookie is never deleted here.
        let late = clock.now().timeIntervalSince(expiresAt) >= 60
        var next = session
        next.unavailable =
            late
            ? ZitadelAuthError(.loginRequired, loginURL: loginURL(session.team, nil))
            : ZitadelAuthError(.tryAgain)
        return (next, nil)
    }
}
