import Foundation

public let zitadelAccessKey = "com.zitadel/access"

public struct ZitadelLoginRule: Sendable, Equatable {
    public var mfa: Bool?
    public var maxAgeSeconds: Int?
    public var acr: [String]?
    public init(mfa: Bool? = nil, maxAgeSeconds: Int? = nil, acr: [String]? = nil) {
        self.mfa = mfa
        self.maxAgeSeconds = maxAgeSeconds
        self.acr = acr
    }
}

public struct ZitadelTeamRule: Sendable, Equatable {
    public var required: Bool?
    public var argument: String?
    public init(required: Bool? = nil, argument: String? = nil) {
        self.required = required
        self.argument = argument
    }
}

public enum ZitadelProof: String, Sendable { case dpop }

/// Who may use a tool, a prompt or a resource.
public struct ZitadelPolicy: Sendable, Equatable {
    public var `public`: Bool?
    public var scopes: [String]?
    public var roles: [String]?
    public var callers: [ZitadelPrincipalKind]?
    public var team: ZitadelTeamRule?
    public var login: ZitadelLoginRule?
    public var proof: ZitadelProof?
    public var visibleToEveryone: Bool?
    public var coaz: [ZitadelCoazEvaluation]?

    public init(
        public open: Bool? = nil, scopes: [String]? = nil, roles: [String]? = nil,
        callers: [ZitadelPrincipalKind]? = nil, team: ZitadelTeamRule? = nil, login: ZitadelLoginRule? = nil,
        proof: ZitadelProof? = nil, visibleToEveryone: Bool? = nil, coaz: [ZitadelCoazEvaluation]? = nil
    ) {
        self.public = open
        self.scopes = scopes
        self.roles = roles
        self.callers = callers
        self.team = team
        self.login = login
        self.proof = proof
        self.visibleToEveryone = visibleToEveryone
        self.coaz = coaz
    }

    // The `_meta` value. The COAZ mapping is not part of it.
    var access: ZitadelJSONObject {
        var out = ZitadelJSONObject()
        if let open = self.public { out["public"] = .bool(open) }
        if let callers { out["callers"] = ZitadelJSON(callers.map(\.rawValue)) }
        if let team {
            var rule = ZitadelJSONObject()
            if let required = team.required { rule["required"] = .bool(required) }
            if let argument = team.argument { rule["argument"] = .string(argument) }
            out["team"] = .object(rule)
        }
        if let login {
            var rule = ZitadelJSONObject()
            if let mfa = login.mfa { rule["mfa"] = .bool(mfa) }
            if let age = login.maxAgeSeconds { rule["maxAgeSeconds"] = ZitadelJSON(age) }
            if let acr = login.acr { rule["acr"] = ZitadelJSON(acr) }
            out["login"] = .object(rule)
        }
        if let proof { out["proof"] = .string(proof.rawValue) }
        if let visibleToEveryone { out["visibleToEveryone"] = .bool(visibleToEveryone) }
        if let scopes { out["scopes"] = ZitadelJSON(scopes) }
        if let roles { out["roles"] = ZitadelJSON(roles) }
        return out
    }
}

private func names(_ value: ZitadelJSON) -> [String]? {
    guard let list = value.array else { return nil }
    let found = list.compactMap(\.string).filter { !$0.isEmpty }
    return found.count == list.count ? found : nil
}

/// Reads the access rule of `_meta`. An unknown field or a wrong value fails.
public func parseZitadelPolicy(_ value: ZitadelJSON) throws -> ZitadelPolicy {
    let invalid = ZitadelAuthError.config("access")
    guard let fields = value.object else { throw invalid }
    var policy = ZitadelPolicy()
    for (key, one) in fields {
        switch key {
        case "public":
            guard let found = one.bool else { throw invalid }
            policy.public = found
        case "visibleToEveryone":
            guard let found = one.bool else { throw invalid }
            policy.visibleToEveryone = found
        case "scopes":
            guard let found = names(one) else { throw invalid }
            policy.scopes = found
        case "roles":
            guard let found = names(one) else { throw invalid }
            policy.roles = found
        case "callers":
            guard let list = one.array, !list.isEmpty else { throw invalid }
            policy.callers = try list.map {
                guard let kind = $0.string.flatMap(ZitadelPrincipalKind.init) else { throw invalid }
                return kind
            }
        case "team":
            guard let object = one.object else { throw invalid }
            var rule = ZitadelTeamRule()
            for (name, item) in object {
                if name == "required", let found = item.bool {
                    rule.required = found
                } else if name == "argument", let found = item.string, !found.isEmpty {
                    rule.argument = found
                } else {
                    throw invalid
                }
            }
            policy.team = rule
        case "login":
            guard let object = one.object else { throw invalid }
            var rule = ZitadelLoginRule()
            for (name, item) in object {
                if name == "mfa", let found = item.bool {
                    rule.mfa = found
                } else if name == "maxAgeSeconds", let found = item.number, found > 0, found == found.rounded(),
                    found < 1e15
                {
                    rule.maxAgeSeconds = Int(found)
                } else if name == "acr", let found = names(item) {
                    rule.acr = found
                } else {
                    throw invalid
                }
            }
            policy.login = rule
        case "proof":
            guard one.string == "dpop" else { throw invalid }
            policy.proof = .dpop
        default: throw invalid
        }
    }
    if policy.public == true, fields.keys.count > 1 { throw invalid }
    return policy
}

/// The policy helpers. Each returns what goes into `_meta`.
public enum ZitadelPolicyMeta {
    public static func create(_ policy: ZitadelPolicy) throws -> ZitadelJSONObject {
        let questions = policy.coaz ?? []
        for question in questions { try checkCoaz(question) }
        var out = ZitadelJSONObject()
        let access = policy.access
        if !access.keys.isEmpty {
            _ = try parseZitadelPolicy(.object(access))
            out[zitadelAccessKey] = .object(access)
        }
        let caller: ZitadelJSON = ["type": "identity", "id": "$token.sub"]
        if questions.count == 1 {
            var one = questions[0].json
            one["subject"] = caller
            out[zitadelCoazKey] = ["evaluation": .object(one)]
        } else if questions.count > 1 {
            // The subject is the caller of all questions, so it is written once.
            let list: [ZitadelJSON] = questions.map {
                var one = ZitadelJSONObject([("action", ["name": .string($0.action)]), ("resource", $0.resource.json)])
                if let context = $0.context { one["context"] = .object(context) }
                return .object(one)
            }
            out[zitadelCoazKey] = ["subject": caller, "evaluations": .array(list)]
        }
        return out
    }

    public static func roles(_ names: String...) throws -> ZitadelJSONObject {
        try create(ZitadelPolicy(roles: names))
    }

    public static func scopes(_ names: String...) throws -> ZitadelJSONObject {
        try create(ZitadelPolicy(scopes: names))
    }

    public static func arg(_ name: String) -> String { "$params.arguments.\(name)" }

    public static func coaz(_ action: String, _ resourceType: String, _ id: String) throws -> ZitadelJSONObject {
        try create(
            ZitadelPolicy(coaz: [
                ZitadelCoazEvaluation(action: action, resource: ZitadelCoazResource(type: resourceType, id: id))
            ]))
    }
}
