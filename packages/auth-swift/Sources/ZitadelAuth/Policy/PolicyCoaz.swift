import Foundation

public let zitadelCoazKey = "net.openid.authzen/coaz-mcp"

public struct ZitadelCoazResource: Sendable, Equatable {
    public var type: String
    public var id: String
    public init(type: String, id: String) {
        self.type = type
        self.id = id
    }
    var json: ZitadelJSON { ["type": .string(type), "id": .string(id)] }
}

/// One question of a COAZ mapping. Its texts can be expressions.
public struct ZitadelCoazEvaluation: Sendable, Equatable {
    public var subject: ZitadelCoazResource?
    public var action: String
    public var resource: ZitadelCoazResource
    public var context: ZitadelJSONObject?

    public init(
        subject: ZitadelCoazResource? = nil, action: String, resource: ZitadelCoazResource,
        context: ZitadelJSONObject? = nil
    ) {
        self.subject = subject
        self.action = action
        self.resource = resource
        self.context = context
    }

    public static func == (a: Self, b: Self) -> Bool { a.json == b.json }

    var json: ZitadelJSONObject {
        var out = ZitadelJSONObject()
        if let subject { out["subject"] = subject.json }
        out["action"] = ["name": .string(action)]
        out["resource"] = resource.json
        if let context { out["context"] = .object(context) }
        return out
    }
}

private func invalidMapping() -> ZitadelAuthError { .config("coaz") }

private func checkValues(_ value: ZitadelJSON) throws {
    switch value {
    case .string(let text):
        if text.hasPrefix("$"), !text.hasPrefix("$$"), expressionPath(text.dropFirst()) == nil {
            throw invalidMapping()
        }
    case .array(let list): for one in list { try checkValues(one) }
    case .object(let object): for (_, one) in object { try checkValues(one) }
    default: break
    }
}

func checkCoaz(_ evaluation: ZitadelCoazEvaluation) throws {
    if let subject = evaluation.subject, subject.id != "$token.sub" { throw invalidMapping() }
    try checkValues(.object(evaluation.json))
}

private func parseEvaluation(_ value: ZitadelJSONObject) throws -> ZitadelCoazEvaluation {
    let members: Set<String> = ["subject", "action", "resource", "context"]
    guard value.keys.allSatisfy(members.contains), let action = value["action"]?["name"]?.string,
        let type = value["resource"]?["type"]?.string, let id = value["resource"]?["id"]?.string
    else { throw invalidMapping() }
    var subject: ZitadelCoazResource?
    if let found = value["subject"] {
        guard found["id"]?.string == "$token.sub" else { throw invalidMapping() }
        subject = ZitadelCoazResource(type: found["type"]?.string ?? "identity", id: "$token.sub")
    }
    var context: ZitadelJSONObject?
    if let found = value["context"] {
        guard let object = found.object else { throw invalidMapping() }
        context = object
    }
    let evaluation = ZitadelCoazEvaluation(
        subject: subject, action: action, resource: ZitadelCoazResource(type: type, id: id), context: context)
    try checkValues(.object(value))
    return evaluation
}

/// The questions of a mapping.
public func zitadelCoazQuestions(_ mapping: ZitadelJSON) throws -> [ZitadelCoazEvaluation] {
    guard let top = mapping.object else { throw invalidMapping() }
    if let evaluation = top["evaluation"]?.object, top.keys.count == 1 { return [try parseEvaluation(evaluation)] }
    // The subject is the caller of all questions, never of one.
    guard top["evaluation"] == nil, let list = top["evaluations"]?.array, !list.isEmpty,
        list.allSatisfy({ $0["subject"] == nil })
    else { throw invalidMapping() }
    return try list.map { one in
        var merged = ZitadelJSONObject()
        for (key, value) in top where key != "evaluations" { merged[key] = value }
        for (key, value) in one.object ?? ZitadelJSONObject() { merged[key] = value }
        return try parseEvaluation(merged)
    }
}

/// Fills the expressions of a question with the claims and the parameters.
public func zitadelFillCoaz(
    _ evaluation: ZitadelCoazEvaluation, token: ZitadelJSON, params: ZitadelJSON,
    evaluator: any ZitadelExpressionEvaluator = ZitadelCelSubset()
) throws -> ZitadelEvaluation {
    try checkCoaz(evaluation)
    func text(_ expression: String) throws -> String {
        switch try evaluator.evaluate(expression, token: token, params: params) {
        case .string(let value) where !value.isEmpty: return value
        // A whole number up to 2^53-1 is the same ID for every reader of the message.
        case .number(let value) where value == value.rounded() && abs(value) <= 9_007_199_254_740_991:
            return String(Int(value))
        default: throw invalidMapping()
        }
    }
    // A missing optional value leaves its member out.
    func fill(_ value: ZitadelJSON) throws -> ZitadelJSON? {
        switch value {
        case .string(let found):
            return found.hasPrefix("$") ? try evaluator.evaluate(found, token: token, params: params) : value
        case .array(let list): return .array(try list.compactMap(fill))
        case .object(let object):
            var out = ZitadelJSONObject()
            for (key, item) in object { if let filled = try fill(item) { out[key] = filled } }
            return .object(out)
        default: return value
        }
    }
    return ZitadelEvaluation(
        subject: ZitadelEntity(type: evaluation.subject?.type ?? "identity", id: try text("$token.sub")),
        action: try text(evaluation.action),
        resource: ZitadelEntity(type: try text(evaluation.resource.type), id: try text(evaluation.resource.id)),
        context: try fill(.object(evaluation.context ?? ZitadelJSONObject()))?.object ?? ZitadelJSONObject())
}

/// Whether a method of MCP needs a decision.
func needsDecision(_ method: String?) -> Bool {
    guard let method else { return false }
    return !["initialize", "ping", "server/discover"].contains(method) && !method.hasPrefix("notifications/")
}

/// The questions of a message, or `nil` for a method that no question covers.
public func zitadelQuestionsOf(
    principal: ZitadelPrincipal, message: ZitadelJSON, mappings: [ZitadelJSON], audiences: [String],
    evaluator: any ZitadelExpressionEvaluator = ZitadelCelSubset()
) throws -> [ZitadelEvaluation]? {
    let params = message["params"]?.object ?? ZitadelJSONObject()
    if !mappings.isEmpty {
        return try mappings.flatMap(zitadelCoazQuestions).map {
            try zitadelFillCoaz(
                $0, token: .object(principal.claims), params: .object(params), evaluator: evaluator)
        }
    }
    let audience = principal.claims["aud"]?.strings ?? []
    let server =
        principal.claims["aud"]?.string ?? audiences.first { audience.contains($0) } ?? audiences.first ?? ""
    let method = message["method"]?.string ?? ""
    let agent = principal.clientId
    // Values of the request are data, never expressions.
    func question(_ type: String, _ id: ZitadelJSON?, _ extra: [(String, ZitadelJSON)] = []) -> [ZitadelEvaluation] {
        var context = ZitadelJSONObject()
        if let agent { context["agent"] = .string(agent.value) }
        for (key, value) in extra { context[key] = value }
        let name = id?.string ?? id.flatMap { $0 == .null ? nil : $0.text() } ?? ""
        return [
            ZitadelEvaluation(
                subject: ZitadelEntity(type: "identity", id: principal.id.value), action: method,
                resource: ZitadelEntity(type: type, id: name), context: context)
        ]
    }
    let whole = ZitadelJSON.string(server)
    switch method {
    case "tools/list", "resources/list", "resources/templates/list", "prompts/list", "tasks/list":
        return question("mcp_server", whole)
    case "logging/setLevel":
        return question("mcp_server", whole, params["level"].map { [("level", $0)] } ?? [])
    case "tools/call": return question("tool", params["name"])
    case "prompts/get": return question("prompt", params["name"])
    case "resources/read", "resources/subscribe", "resources/unsubscribe": return question("resource", params["uri"])
    case "completion/complete":
        let ref = params["ref"]
        return ref?["type"]?.string == "ref/prompt"
            ? question("prompt", ref?["name"]) : question("resource", ref?["uri"])
    case "tasks/get", "tasks/result", "tasks/cancel": return question("task", params["taskId"])
    case "subscriptions/listen":
        // Each resource is asked about as its own message.
        return question("mcp_server", whole, params["notifications"].map { [("notifications", $0)] } ?? [])
    default: return nil
    }
}

func coazError(_ id: ZitadelJSON?, _ code: Int) -> ZitadelHttpResponse {
    let body: ZitadelJSON = [
        "jsonrpc": "2.0", "id": id ?? .null,
        "error": ["code": ZitadelJSON(code), "message": code == -32602 ? "config_invalid" : "permission_missing"],
    ]
    var headers = ZitadelHeaders()
    headers.set("content-type", "application/json")
    return ZitadelHttpResponse(status: 200, headers: headers, body: Data(body.text().utf8))
}
