import Foundation

public enum ZitadelPrincipalKind: String, Sendable { case user, service }

/// Who a token is about.
public struct ZitadelPrincipal: Sendable, CustomStringConvertible, CustomReflectable {
    public let kind: ZitadelPrincipalKind
    public let id: ZitadelUserId
    public private(set) var team: ZitadelTeamId?
    public let clientId: ZitadelClientId?
    public let scopes: [ZitadelScope]
    public let acr: String?
    public let amr: [String]
    public let authTime: Date?
    public let actor: ZitadelUserId?
    public let claims: ZitadelClaims
    private let roleTeams: [String: [ZitadelTeamId]]
    public let token: ZitadelAccessToken?

    public init(
        kind: ZitadelPrincipalKind, id: ZitadelUserId, team: ZitadelTeamId? = nil, clientId: ZitadelClientId? = nil,
        roles: [String: [ZitadelTeamId]] = [:], scopes: [ZitadelScope] = [], acr: String? = nil, amr: [String] = [],
        authTime: Date? = nil, actor: ZitadelUserId? = nil, claims: ZitadelClaims = ZitadelClaims(),
        token: ZitadelAccessToken? = nil
    ) {
        self.kind = kind
        self.id = id
        self.team = team
        self.clientId = clientId
        roleTeams = roles
        self.scopes = scopes
        self.acr = acr
        self.amr = amr
        self.authTime = authTime
        self.actor = actor
        self.claims = claims
        self.token = token
    }

    /// The roles that the principal has in `team`, or in any team.
    public func roles(in team: ZitadelTeamId? = nil) -> [ZitadelRole] {
        roleTeams.filter { team == nil || $0.value.contains(team!) }.keys.sorted().compactMap { try? ZitadelRole($0) }
    }

    public func hasRole(_ role: ZitadelRole, team: ZitadelTeamId? = nil) -> Bool { roles(in: team).contains(role) }

    /// Whether the principal has the role in the given or its active team.
    public func holds(_ role: ZitadelRole, team: ZitadelTeamId? = nil) -> Bool {
        guard let teams = roleTeams[role.value], let wanted = team ?? self.team else { return false }
        return teams.contains(wanted)
    }

    public func withTeam(_ team: ZitadelTeamId) -> ZitadelPrincipal {
        var out = self
        out.team = team
        return out
    }

    public func hasScope(_ scope: ZitadelScope) -> Bool { scopes.contains(scope) }

    public var json: ZitadelJSON {
        var out = ZitadelJSONObject([("kind", .string(kind.rawValue)), ("id", .string(id.value))])
        if let team { out["team"] = .string(team.value) }
        if let clientId { out["clientId"] = .string(clientId.value) }
        out["roles"] = ZitadelJSON(roles().map(\.value))
        out["scopes"] = ZitadelJSON(scopes.map(\.value))
        if let actor { out["actor"] = .string(actor.value) }
        return .object(out)
    }

    public var description: String { "\(kind.rawValue) \(id)" }
    public var customMirror: Mirror {
        Mirror(self, children: ["kind": kind.rawValue, "id": id.value, "team": team?.value ?? ""])
    }
}

/// What a token must be for.
public struct ZitadelExpectation: Sendable {
    public var issuer: ZitadelIssuer
    public var audiences: [ZitadelAudience]
    public var tokenType: String?

    public init(issuer: ZitadelIssuer, audiences: [ZitadelAudience], tokenType: String? = nil) {
        self.issuer = issuer
        self.audiences = audiences
        self.tokenType = tokenType
    }

    public func check() throws {
        guard !audiences.isEmpty else { throw ZitadelAuthError.config("expectation") }
    }
}

public protocol ZitadelTokenVerifier: Sendable {
    func verify(_ token: ZitadelAccessToken, expecting: ZitadelExpectation) async throws -> ZitadelPrincipal
}

/// What differs between the versions of ZITADEL.
public protocol ZitadelDialect: Sendable {
    func scopes(team: ZitadelTeamId?, idpHint: ZitadelIdpId?, projects: [ZitadelProjectId]) -> [ZitadelScope]
    func principal(_ claims: ZitadelClaims, token: ZitadelAccessToken?) throws -> ZitadelPrincipal
}

private func text(_ value: ZitadelJSON?) -> String? { value?.string.flatMap { $0.isEmpty ? nil : $0 } }

private func texts(_ value: ZitadelJSON?) -> [String] {
    let list = value?.array ?? (value.map { [$0] } ?? [])
    return list.compactMap(\.string).filter { !$0.isEmpty }
}

private func makePrincipal(
    _ claims: ZitadelClaims, _ token: ZitadelAccessToken?, team: String?, roles: [String: [ZitadelTeamId]],
    delegationShowsLogin: Bool = false
) throws -> ZitadelPrincipal {
    guard let id = text(claims["sub"]) else { throw ZitadelAuthError(.tokenInvalid) }
    let clientId = text(claims["client_id"])
    // A time that no date can hold counts as absent.
    let authTime = claims["auth_time"]?.number.flatMap { abs($0) < 1e15 ? $0 : nil }
    // A machine token of ZITADEL v4 has the account name of the machine as client_id, and
    // its introspection has amr and auth_time too. A signed access token of a person has no
    // claim of the login, but its audience holds the ID of the application in client_id.
    // A machine is never in its own audience.
    let machine =
        clientId != nil
        && (clientId == id || (clientId == claims["username"]?.string && text(claims["sid"]) == nil))
    let inOwnAudience = clientId.map { texts(claims["aud"]).contains($0) } == true
    let delegated = delegationShowsLogin && text(claims["delegation_id"]) != nil
    let login =
        authTime != nil || text(claims["acr"]) != nil || !texts(claims["amr"]).isEmpty || text(claims["sid"]) != nil
        || inOwnAudience || delegated
    let scopeList = claims["scope"]?.string.map { $0.split(separator: " ").map(String.init) } ?? texts(claims["scope"])
    return ZitadelPrincipal(
        kind: !machine && login ? .user : .service, id: try ZitadelUserId(id),
        team: try team.map(ZitadelTeamId.init), clientId: try clientId.map(ZitadelClientId.init), roles: roles,
        scopes: try scopeList.filter { !$0.isEmpty }.map(ZitadelScope.init), acr: text(claims["acr"]),
        amr: texts(claims["amr"]), authTime: authTime.map { Date(timeIntervalSince1970: $0) },
        actor: try text(claims["act"]?["sub"]).map(ZitadelUserId.init), claims: claims, token: token)
}

public struct ZitadelV4Dialect: ZitadelDialect {
    public init() {}

    public func scopes(team: ZitadelTeamId?, idpHint: ZitadelIdpId?, projects: [ZitadelProjectId]) -> [ZitadelScope] {
        var out = ["urn:zitadel:iam:user:resourceowner", "urn:zitadel:iam:org:projects:roles"]
        if let team { out.append("urn:zitadel:iam:org:id:\(team)") }
        if let idpHint { out.append("urn:zitadel:iam:org:idp:id:\(idpHint)") }
        out += projects.map { "urn:zitadel:iam:org:project:id:\($0):aud" }
        return out.compactMap { try? ZitadelScope($0) }
    }

    public func principal(_ claims: ZitadelClaims, token: ZitadelAccessToken?) throws -> ZitadelPrincipal {
        // Roles are an object, `{role: {organizationId: domain}}`.
        var roles: [String: [ZitadelTeamId]] = [:]
        for (role, teams) in claims["urn:zitadel:iam:org:project:roles"]?.object ?? ZitadelJSONObject()
        where !role.isEmpty {
            roles[role] = (teams.object?.keys ?? []).compactMap { try? ZitadelTeamId($0) }
        }
        return try makePrincipal(
            claims, token, team: text(claims["urn:zitadel:iam:user:resourceowner:id"]), roles: roles)
    }
}

public struct ZitadelV5Dialect: ZitadelDialect {
    public init() {}

    public func scopes(team: ZitadelTeamId?, idpHint: ZitadelIdpId?, projects: [ZitadelProjectId]) -> [ZitadelScope] {
        var out: [String] = []
        if let team { out.append("team:\(team)") }
        if let idpHint { out.append("idp:\(idpHint)") }
        return out.compactMap { try? ZitadelScope($0) }
    }

    public func principal(_ claims: ZitadelClaims, token: ZitadelAccessToken?) throws -> ZitadelPrincipal {
        let team = text(claims["team_id"])
        let teams = (try team.map(ZitadelTeamId.init)).map { [$0] } ?? []
        var roles: [String: [ZitadelTeamId]] = [:]
        for role in texts(claims["roles"]) { roles[role] = teams }
        return try makePrincipal(claims, token, team: team, roles: roles, delegationShowsLogin: true)
    }
}
