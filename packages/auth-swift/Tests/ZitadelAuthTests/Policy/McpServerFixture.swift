import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

/// A small MCP server, as the vectors describe their servers.
struct FixtureServer: ZitadelMcpHandler {
    struct Entry: Sendable {
        var name: String
        var meta: ZitadelJSON?
        var schema: ZitadelJSON?
    }

    var tools: [Entry] = []
    var resources: [Entry] = []
    var templates: [Entry] = []
    var prompts: [Entry] = []
    var sessionId: String?

    private func listed(_ entries: [Entry], _ key: String) -> ZitadelJSON {
        .array(
            entries.map { entry in
                var out = ZitadelJSONObject([("name", .string(entry.name))])
                out[key] = .string(entry.name)
                if key == "name" { out["inputSchema"] = entry.schema ?? ["type": "object"] }
                if let meta = entry.meta { out["_meta"] = meta }
                return .object(out)
            })
    }

    func fetch(_ request: ZitadelHttpRequest, authInfo: ZitadelMcpAuthInfo?) async throws -> ZitadelHttpResponse {
        var head = ZitadelHeaders()
        if let sessionId, request.headers["mcp-session-id"] == nil { head.set("mcp-session-id", sessionId) }
        if request.method != "POST" {
            return ZitadelHttpResponse(status: request.method == "DELETE" ? 204 : 200, headers: head)
        }
        head.set("content-type", "application/json")
        let message = try? ZitadelJSON.parse(request.body)
        let result: ZitadelJSON
        switch message?["method"]?.string {
        case "tools/list": result = ["tools": listed(tools, "name")]
        case "resources/list": result = ["resources": listed(resources, "uri")]
        case "resources/templates/list": result = ["resourceTemplates": listed(templates, "uriTemplate")]
        case "prompts/list": result = ["prompts": listed(prompts, "name")]
        default:
            let name = message?["params"]?["name"]?.string ?? "ok"
            let caller = authInfo?.principal.id.value ?? "nobody"
            result = ["content": [["type": "text", "text": .string("\(name) by \(caller)")]]]
        }
        var answer = ZitadelJSONObject([("jsonrpc", "2.0")])
        answer["id"] = message?["id"] ?? .null
        answer["result"] = result
        return ZitadelHttpResponse(
            status: 200, headers: head, body: Data(ZitadelJSON.object(answer).text().utf8))
    }
}

let mcpURL = "https://mcp.example.com/mcp"

struct McpGate {
    let issuer: ZitadelFakeIssuer
    let endpoint: ZitadelMcpEndpoint
    let callers: ZitadelJSON

    init(
        _ server: FixtureServer, callers: ZitadelJSON,
        _ change: (inout ZitadelMcpEndpointOptions, ZitadelFakeIssuer) throws -> Void = { _, _ in }
    ) throws {
        issuer = ZitadelFakeIssuer()
        let auth = try ZitadelAuth(issuer.config(), options: ZitadelAuthOptions(services: issuer.services))
        var options = ZitadelMcpEndpointOptions(resourceURL: try ZitadelResourceUrl(mcpURL))
        try change(&options, issuer)
        endpoint = try ZitadelMcpEndpoint(auth, server, options)
        self.callers = callers
    }

    func send(_ caller: String?, _ body: Data, audience: String = mcpURL, headers extra: [String: String] = [:])
        async throws -> ZitadelHttpResponse
    {
        var head = ZitadelHeaders()
        head.set("content-type", "application/json")
        head.set("accept", "application/json, text/event-stream")
        for (name, value) in extra { head.set(name, value) }
        if let caller {
            let who = try #require(callers[caller])
            let team = who["team"]!.string!
            var claims = ZitadelJSONObject([("sub", .string(caller)), ("aud", .array([.string(audience)]))])
            claims["scope"] = .string((who["scopes"]?.strings ?? []).joined(separator: " "))
            claims["amr"] = who["mfa"]?.bool == true ? ["pwd", "mfa"] : ["pwd"]
            claims["auth_time"] = ZitadelJSON(Int(issuer.clock.now().timeIntervalSince1970))
            claims["urn:zitadel:iam:user:resourceowner:id"] = .string(team)
            claims["urn:zitadel:iam:org:project:roles"] = .object(
                ZitadelJSONObject(
                    (who["roles"]?.strings ?? []).map { ($0, .object(ZitadelJSONObject([(team, "x")]))) }))
            head.set("authorization", "Bearer \(try await issuer.token(claims))")
        }
        return await endpoint.fetch(ZitadelHttpRequest(method: "POST", url: mcpURL, headers: head, body: body))
    }

    func call(
        _ caller: String?, _ method: String, _ params: ZitadelJSONObject = ZitadelJSONObject(),
        audience: String = mcpURL, headers: [String: String] = [:]
    ) async throws -> ZitadelHttpResponse {
        var message = ZitadelJSONObject([("jsonrpc", "2.0"), ("id", ZitadelJSON(1))])
        message["method"] = .string(method)
        message["params"] = .object(params)
        return try await send(
            caller, Data(ZitadelJSON.object(message).text().utf8), audience: audience, headers: headers)
    }
}

/// `{"com.zitadel/access": rule}`, or nothing.
func meta(_ rule: ZitadelJSON?) -> ZitadelJSON? {
    guard let rule, rule != .null else { return nil }
    return .object(ZitadelJSONObject([(zitadelAccessKey, rule)]))
}

func entry(_ name: String, _ rule: ZitadelJSON? = nil) -> FixtureServer.Entry {
    FixtureServer.Entry(name: name, meta: meta(rule))
}

/// A mapping of the COAZ profile with one question.
func mapping(_ action: String, _ type: String, _ id: String) -> ZitadelJSON {
    .object((try? ZitadelPolicyMeta.coaz(action, type, id)) ?? ZitadelJSONObject())
}

let adminRole: ZitadelJSON = ["admin": ["t": "x"]]
let inTeam: ZitadelJSON = ["urn:zitadel:iam:user:resourceowner:id": "t"]
let adminInTeam: ZitadelJSON = [
    "urn:zitadel:iam:user:resourceowner:id": "t", "urn:zitadel:iam:org:project:roles": adminRole,
]

/// A handler made of one closure.
struct ClosureMcpHandler: ZitadelMcpHandler {
    let run: @Sendable (ZitadelHttpRequest, ZitadelMcpAuthInfo?) async throws -> ZitadelHttpResponse

    init(
        _ run: @escaping @Sendable (ZitadelHttpRequest, ZitadelMcpAuthInfo?) async throws -> ZitadelHttpResponse
    ) {
        self.run = run
    }

    func fetch(_ request: ZitadelHttpRequest, authInfo: ZitadelMcpAuthInfo?) async throws -> ZitadelHttpResponse {
        try await run(request, authInfo)
    }
}

/// What a test saw or changes while the endpoint runs.
final class Box<Value: Sendable>: @unchecked Sendable {
    private let lock = NSLock()
    private var held: Value

    init(_ value: Value) { held = value }

    var value: Value { lock.withLock { held } }

    @discardableResult
    func change<T>(_ work: (inout Value) -> T) -> T { lock.withLock { work(&held) } }
}

/// A decision point that records its questions.
final class Pdp: ZitadelCoazEvaluator {
    private let calls = Box<[[ZitadelEvaluation]]>([])
    private let answer: @Sendable (Int, [ZitadelEvaluation]) throws -> [ZitadelAnswer]

    init(_ answer: @escaping @Sendable (Int, [ZitadelEvaluation]) throws -> [ZitadelAnswer]) {
        self.answer = answer
    }

    convenience init(allowed: Bool = true) {
        self.init { _, questions in questions.map { _ in ZitadelAnswer(allowed: allowed) } }
    }

    var batches: [[ZitadelEvaluation]] { calls.value }
    var asked: [ZitadelEvaluation] { calls.value.flatMap { $0 } }

    func evaluate(_ questions: [ZitadelEvaluation]) async throws -> [ZitadelAnswer] {
        let count = calls.change { all in
            all.append(questions)
            return all.count
        }
        return try answer(count, questions)
    }
}

/// An endpoint over `handler` that also takes the tokens of the client of the fake issuer.
struct McpApp {
    let issuer: ZitadelFakeIssuer
    let endpoint: ZitadelMcpEndpoint

    init(
        _ handler: any ZitadelMcpHandler = hardServer(),
        _ change: (inout ZitadelMcpEndpointOptions, ZitadelFakeIssuer) throws -> Void = { _, _ in },
        services: ((inout ZitadelServices) -> Void)? = nil, issuerName: String? = nil
    ) throws {
        let issuer = ZitadelFakeIssuer()
        var made = issuer.services
        services?(&made)
        var config = try issuer.config()
        var authOptions = ZitadelAuthOptions(services: made)
        if let issuerName {
            config.issuer = try ZitadelIssuer(issuerName)
            authOptions.serverMetadata = try ZitadelServerMetadata.parse(
                [
                    "issuer": .string(issuerName), "authorization_endpoint": .string("\(issuerName)/authorize"),
                    "token_endpoint": .string("\(issuerName)/token"), "jwks_uri": .string("\(issuerName)/keys"),
                ], issuer: issuerName)
            authOptions.signingKeys = [try issuer.publicKey()]
        }
        let auth = try ZitadelAuth(config, options: authOptions)
        var options = ZitadelMcpEndpointOptions(resourceURL: try ZitadelResourceUrl(mcpURL))
        options.audiences = [try ZitadelAudience(issuer.clientId)]
        try change(&options, issuer)
        self.issuer = issuer
        endpoint = try ZitadelMcpEndpoint(auth, handler, options)
    }

    func token(_ claims: ZitadelJSON) async throws -> String {
        try await issuer.token(claims.object ?? ZitadelJSONObject())
    }

    /// A request with the token of `claims`, or without a token.
    func http(
        _ method: String, claims: ZitadelJSON? = nil, headers: [String: String] = [:], body: String? = nil,
        url: String = mcpURL
    ) async throws -> ZitadelHttpResponse {
        var head = ZitadelHeaders()
        head.set("content-type", "application/json")
        head.set("accept", "application/json, text/event-stream")
        if let claims { head.set("authorization", "Bearer \(try await token(claims))") }
        for (name, value) in headers { head.set(name, value) }
        return await endpoint.fetch(
            ZitadelHttpRequest(method: method, url: url, headers: head, body: Data((body ?? "").utf8)))
    }

    func request(
        _ method: String, _ params: ZitadelJSON = [:], _ claims: ZitadelJSON? = nil,
        headers: [String: String] = [:], id: Int = 1
    ) async throws -> ZitadelHttpResponse {
        try await http("POST", claims: claims, headers: headers, body: message(method, params, id: id))
    }

    func call(_ name: String, _ claims: ZitadelJSON? = nil, _ arguments: ZitadelJSON = [:]) async throws
        -> ZitadelHttpResponse
    {
        try await request("tools/call", ["name": .string(name), "arguments": arguments], claims)
    }
}

func message(_ method: String, _ params: ZitadelJSON = [:], id: Int = 1) -> String {
    ZitadelJSON.object(
        ZitadelJSONObject([
            ("jsonrpc", "2.0"), ("id", ZitadelJSON(id)), ("method", .string(method)), ("params", params),
        ])
    ).text()
}

/// The sorted `key` of the entries of a list answer.
func listed(_ response: ZitadelHttpResponse, _ key: String = "name") throws -> [String] {
    let raw = response.text
    let line = raw.split(separator: "\n").first { $0.hasPrefix("data:") }
    let answer = try ZitadelJSON.parse(line.map { String($0.dropFirst(5)) } ?? raw)
    let result = try #require(answer["result"]?.object)
    let list = try #require(result.compactMap { $0.1.array }.first)
    return list.compactMap { $0[key]?.string }.sorted()
}

let refundMapping = mapping("refund", "invoice", "1")

/// A server whose entries try the edges of the rules.
func hardServer(extraTools: [FixtureServer.Entry] = []) -> FixtureServer {
    var pubmapped = refundMapping.object!
    pubmapped[zitadelAccessKey] = ["public": true]
    var server = FixtureServer()
    server.tools =
        [
            entry("plain"), entry("pub", ["public": true]),
            FixtureServer.Entry(name: "mapped", meta: refundMapping),
            FixtureServer.Entry(name: "pubmapped", meta: .object(pubmapped)),
            entry("admin", ["roles": ["admin"]]), entry("owner_team", ["team": ["required": true]]),
            entry("scoped", ["scopes": ["todos:delete"]]), entry("machine", ["callers": ["service"]]),
        ] + extraTools
    server.templates = [
        entry("note://{id}", ["roles": ["admin"]]), entry("note://{+rest}", ["public": true]),
        entry("https://files.example/{+path}"),
        FixtureServer.Entry(name: "todo://{id}", meta: mapping("watch", "todo", "$params.uri")),
    ]
    server.resources = [entry("note://hidden", ["public": true])]
    server.prompts = [entry("ask", ["roles": ["admin"]])]
    return server
}

/// A server that opens the session `s1` and answers nothing else.
func sessionful() -> ClosureMcpHandler {
    ClosureMcpHandler { request, _ in
        var headers = ZitadelHeaders()
        if request.headers["mcp-session-id"] == nil { headers.set("mcp-session-id", "s1") }
        return ZitadelHttpResponse(status: 200, headers: headers)
    }
}
