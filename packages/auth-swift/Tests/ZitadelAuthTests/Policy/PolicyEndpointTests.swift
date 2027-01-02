import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private func access(_ rule: ZitadelJSON?) -> ZitadelJSON? {
    guard let rule, rule != .null else { return nil }
    return .object(ZitadelJSONObject([("com.zitadel/access", rule)]))
}

private func broken(_ rule: ZitadelJSON) -> ZitadelJSON {
    .object(ZitadelJSONObject([("com.zitadel/access", rule)]))
}

private func entries(_ value: ZitadelJSON?) -> [FixtureServer.Entry] {
    (value?.object ?? ZitadelJSONObject()).map { FixtureServer.Entry(name: $0.0, meta: access($0.1)) }
}

private let shared: ZitadelJSON = [
    "callers": [
        "ada": ["team": "acme", "roles": [], "scopes": []],
        "boss": ["team": "acme", "roles": ["admin"], "scopes": ["todos:delete"]],
    ],
    "visibility": [
        "entries": [
            "open": ["public": true],
            "plain": .null,
            "admin": ["roles": ["admin"]],
            "admin_shown": ["roles": ["admin"], "visibleToEveryone": true],
            "admin_hidden": ["roles": ["admin"], "visibleToEveryone": false],
            "team_shown": ["team": ["required": true], "visibleToEveryone": true],
            "scoped": ["scopes": ["todos:delete"]],
            "plain_shown": ["visibleToEveryone": true],
        ]
    ],
    "noAnonymousListing": ["method": "tools/list", "status": 401],
    "uris": [
        "resources": [
            "https://tools.example/secret": ["roles": ["admin"]],
            "note://vault/secret": ["roles": ["admin"]],
            "file:///docs/admin": ["roles": ["admin"]],
            "http://tools.example/plain": ["roles": ["admin"]],
            "https://[::1]/secret": ["roles": ["admin"]],
            "doc://list": .null,
        ],
        "templates": ["doc://{+path}", "https://{+rest}", "http://{+rest}", "note://{+rest}", "file://{+rest}"],
    ],
]

private let uriCases: [Vector] = [
    Vector(id: "doc://a%20b", value: ["caller": "ada", "uri": "doc://a%20b", "status": 200]),
    Vector(id: "doc://a%3Ab", value: ["caller": "ada", "uri": "doc://a%3Ab", "status": 200]),
    Vector(id: "doc://list", value: ["caller": "ada", "uri": "doc://list", "status": 200]),
    Vector(id: "doc://list?page=2", value: ["caller": "ada", "uri": "doc://list?page=2", "status": 403]),
    Vector(
        id: "https://tools.example/other",
        value: ["caller": "ada", "uri": "https://tools.example/other", "status": 200]),
    Vector(
        id: "https://tools.example/secret boss",
        value: ["caller": "boss", "uri": "https://tools.example/secret", "status": 200]),
    Vector(
        id: "https://tools.example/secret",
        value: ["caller": "ada", "uri": "https://tools.example/secret", "status": 403]),
    Vector(
        id: "https://tools.example./secret",
        value: ["caller": "ada", "uri": "https://tools.example./secret", "status": 403]),
    Vector(
        id: "https://u@tools.example/secret",
        value: ["caller": "ada", "uri": "https://u@tools.example/secret", "status": 403]),
    Vector(
        id: "https://tools.example:443/secret",
        value: ["caller": "ada", "uri": "https://tools.example:443/secret", "status": 403]),
    Vector(
        id: "https://u@tools.example.:443/secret",
        value: ["caller": "ada", "uri": "https://u@tools.example.:443/secret", "status": 403]),
    Vector(
        id: "https://tools.example:/secret",
        value: ["caller": "ada", "uri": "https://tools.example:/secret", "status": 403]),
    Vector(
        id: "https://tools.example:0443/secret",
        value: ["caller": "ada", "uri": "https://tools.example:0443/secret", "status": 403]),
    Vector(id: "file://u@/docs/admin", value: ["caller": "ada", "uri": "file://u@/docs/admin", "status": 403]),
    Vector(
        id: "https://u:pw@tools.example/secret/",
        value: ["caller": "ada", "uri": "https://u:pw@tools.example/secret/", "status": 403]),
    Vector(
        id: "http://tools.example:80/plain",
        value: ["caller": "ada", "uri": "http://tools.example:80/plain", "status": 403]),
    Vector(id: "https://[::1]:443/secret", value: ["caller": "ada", "uri": "https://[::1]:443/secret", "status": 403]),
    Vector(
        id: "https://tools.example:8443/secret",
        value: ["caller": "ada", "uri": "https://tools.example:8443/secret", "status": 200]),
    Vector(
        id: "https://tools.example.org/secret",
        value: ["caller": "ada", "uri": "https://tools.example.org/secret", "status": 200]),
    Vector(id: "note://vault./secret", value: ["caller": "ada", "uri": "note://vault./secret", "status": 403]),
    Vector(id: "note://u@vault/secret", value: ["caller": "ada", "uri": "note://u@vault/secret", "status": 403]),
    Vector(id: "note://vault/other", value: ["caller": "ada", "uri": "note://vault/other", "status": 200]),
]

private let sessionCases: [Vector] = [
    Vector(
        id: "the first token claims a session without one",
        value: [
            "name": "the first token claims a session without one",
            "opener": .null,
            "requests": [
                ["caller": .null, "method": "tools/list", "status": 200],
                ["caller": "ada", "method": "tools/call", "status": 200],
                ["caller": "ada", "method": "tools/list", "status": 200],
                ["caller": "boss", "method": "tools/list", "status": 404],
                ["caller": .null, "method": "tools/list", "status": 404],
                ["caller": .null, "method": "tools/call", "status": 401],
                ["caller": "ada", "method": "tools/call", "status": 200],
            ],
        ]),
    Vector(
        id: "a session opened with a token",
        value: [
            "name": "a session opened with a token",
            "opener": "ada",
            "requests": [
                ["caller": "boss", "method": "tools/list", "status": 404],
                ["caller": .null, "method": "tools/list", "status": 404],
                ["caller": .null, "method": "tools/call", "status": 401],
                ["caller": "ada", "method": "tools/list", "status": 200],
            ],
        ]),
]

private let streamCases: [Vector] = [
    Vector(
        id: "GET without an opener or a caller",
        value: ["opener": .null, "caller": .null, "method": "GET", "status": 200]),
    Vector(
        id: "DELETE without an opener or a caller",
        value: ["opener": .null, "caller": .null, "method": "DELETE", "status": 204]),
    Vector(
        id: "GET of a session opened by ada", value: ["opener": "ada", "caller": .null, "method": "GET", "status": 404]),
    Vector(
        id: "DELETE of a session opened by ada",
        value: ["opener": "ada", "caller": .null, "method": "DELETE", "status": 404]),
    Vector(
        id: "DELETE of a session opened by ada by boss",
        value: ["opener": "ada", "caller": "boss", "method": "DELETE", "status": 404]),
]

private let addressCases: [Vector] = [
    Vector(
        id: "https://tools.example.com:443/mcp with host tools.example.com",
        value: [
            "resource": "https://tools.example.com:443/mcp", "allowed": [], "host": "tools.example.com",
            "origin": "https://tools.example.com", "status": 204,
        ]),
    Vector(
        id: "https://tools.example.com/mcp with host tools.example.com:443",
        value: [
            "resource": "https://tools.example.com/mcp", "allowed": [], "host": "tools.example.com:443",
            "origin": "https://tools.example.com:443", "status": 204,
        ]),
    Vector(
        id: "http://localhost:80/mcp with host localhost",
        value: [
            "resource": "http://localhost:80/mcp", "allowed": [], "host": "localhost", "origin": "http://localhost",
            "status": 204,
        ]),
    Vector(
        id: "https://app.example.com:443 allowed",
        value: [
            "resource": "https://tools.example.com/mcp", "allowed": ["https://app.example.com:443"],
            "host": "tools.example.com", "origin": "https://app.example.com", "status": 204,
        ]),
    Vector(
        id: "http://app.example.com allowed",
        value: [
            "resource": "https://tools.example.com/mcp", "allowed": ["http://app.example.com"],
            "host": "tools.example.com", "origin": "http://app.example.com:80", "status": 204,
        ]),
    Vector(
        id: "https://app.example.com:8443 allowed",
        value: [
            "resource": "https://tools.example.com/mcp", "allowed": ["https://app.example.com:8443"],
            "host": "tools.example.com", "origin": "https://app.example.com", "status": 403,
        ]),
    Vector(
        id: "https://tools.example.com:443/mcp with host other.example.com",
        value: [
            "resource": "https://tools.example.com:443/mcp", "allowed": [], "host": "other.example.com",
            "origin": "https://tools.example.com", "status": 421,
        ]),
]

private let mcpCases: [Vector] = [
    Vector(
        id: "list without a token",
        value: [
            "name": "list without a token", "caller": .null, "status": 200,
            "body": ["jsonrpc": "2.0", "id": 1, "method": "tools/list"], "contains": "open",
        ]),
    Vector(
        id: "public without a token",
        value: [
            "name": "public without a token", "caller": .null, "status": 200,
            "body": ["jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": ["name": "open", "arguments": [:]]],
        ]),
    Vector(
        id: "no token",
        value: [
            "name": "no token", "caller": .null, "status": 401,
            "body": [
                "jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": ["name": "plain", "arguments": [:]],
            ],
            "contains": "resource_metadata",
        ]),
    Vector(
        id: "unknown tool without a token",
        value: [
            "name": "unknown tool without a token", "caller": .null, "status": 401,
            "body": ["jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": ["name": "nope", "arguments": [:]]],
        ]),
    Vector(
        id: "token",
        value: [
            "name": "token", "caller": "ada", "status": 200,
            "body": [
                "jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": ["name": "plain", "arguments": [:]],
            ],
        ]),
    Vector(
        id: "no role",
        value: [
            "name": "no role", "caller": "ada", "status": 403,
            "body": [
                "jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": ["name": "admin", "arguments": [:]],
            ],
        ]),
    Vector(
        id: "role",
        value: [
            "name": "role", "caller": "boss", "status": 200,
            "body": [
                "jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": ["name": "admin", "arguments": [:]],
            ],
        ]),
    Vector(
        id: "no scope",
        value: [
            "name": "no scope", "caller": "ada", "status": 403,
            "body": [
                "jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": ["name": "scoped", "arguments": [:]],
            ],
            "contains": "insufficient_scope",
        ]),
    Vector(
        id: "scope",
        value: [
            "name": "scope", "caller": "boss", "status": 200,
            "body": [
                "jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": ["name": "scoped", "arguments": [:]],
            ],
        ]),
    Vector(
        id: "weak login",
        value: [
            "name": "weak login", "caller": "ada", "status": 401,
            "body": [
                "jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": ["name": "strong", "arguments": [:]],
            ],
            "contains": "insufficient_user_authentication",
        ]),
    Vector(
        id: "strong login",
        value: [
            "name": "strong login", "caller": "boss", "status": 200,
            "body": [
                "jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": ["name": "strong", "arguments": [:]],
            ],
        ]),
    Vector(
        id: "own team",
        value: [
            "name": "own team", "caller": "ada", "status": 200,
            "body": [
                "jsonrpc": "2.0", "id": 1, "method": "tools/call",
                "params": ["name": "team", "arguments": ["team_id": "acme"]],
            ],
        ]),
    Vector(
        id: "other team",
        value: [
            "name": "other team", "caller": "ada", "status": 403,
            "body": [
                "jsonrpc": "2.0", "id": 1, "method": "tools/call",
                "params": ["name": "team", "arguments": ["team_id": "evil"]],
            ],
        ]),
    Vector(
        id: "unknown tool",
        value: [
            "name": "unknown tool", "caller": "ada", "status": 403,
            "body": ["jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": ["name": "nope", "arguments": [:]]],
        ]),
    Vector(
        id: "unknown resource subscription",
        value: [
            "name": "unknown resource subscription", "caller": "ada", "status": 403,
            "body": [
                "jsonrpc": "2.0", "id": 1, "method": "subscriptions/listen",
                "params": ["notifications": ["resourceSubscriptions": ["todo://x"]]],
            ],
        ]),
    Vector(
        id: "unknown completion reference",
        value: [
            "name": "unknown completion reference", "caller": "ada", "status": 403,
            "body": [
                "jsonrpc": "2.0", "id": 1, "method": "completion/complete", "params": ["ref": ["type": "ref/other"]],
            ],
        ]),
    Vector(
        id: "subscribe to unknown resource",
        value: [
            "name": "subscribe to unknown resource", "caller": "ada", "status": 403,
            "body": ["jsonrpc": "2.0", "id": 1, "method": "resources/subscribe", "params": ["uri": "todo://x"]],
        ]),
    Vector(
        id: "broken rule",
        value: [
            "name": "broken rule", "caller": "ada", "status": 500,
            "body": [
                "jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": ["name": "broken", "arguments": [:]],
            ],
        ]),
    Vector(
        id: "repeated key",
        value: [
            "name": "repeated key", "caller": "boss", "status": 400,
            "request": #"{"jsonrpc":"2.0","id":1,"method":"ping","method":"tools/call"}"#,
        ]),
    Vector(
        id: "key in another case",
        value: [
            "name": "key in another case", "caller": "boss", "status": 400,
            "request": #"{"jsonrpc":"2.0","id":1,"Method":"tools/call"}"#,
        ]),
    Vector(
        id: "name in another case",
        value: [
            "name": "name in another case", "caller": "boss", "status": 400,
            "request": #"{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"NAME":"admin"}}"#,
        ]),
    Vector(
        id: "batch",
        value: [
            "name": "batch", "caller": "boss", "status": 400,
            "request": #"[{"jsonrpc":"2.0","id":1,"method":"ping"}]"#,
        ]),
    Vector(
        id: "resources/subscribe on a protected resource",
        value: [
            "name": "resources/subscribe on a protected resource", "caller": "ada",
            "body": ["jsonrpc": "2.0", "id": 1, "method": "resources/subscribe", "params": ["uri": "todo://secret"]],
            "status": 403,
        ]),
    Vector(
        id: "resources/unsubscribe on a protected resource",
        value: [
            "name": "resources/unsubscribe on a protected resource", "caller": "ada",
            "body": ["jsonrpc": "2.0", "id": 1, "method": "resources/unsubscribe", "params": ["uri": "todo://secret"]],
            "status": 403,
        ]),
    Vector(
        id: "resources/read on a protected resource",
        value: [
            "name": "resources/read on a protected resource", "caller": "ada",
            "body": ["jsonrpc": "2.0", "id": 1, "method": "resources/read", "params": ["uri": "todo://secret"]],
            "status": 403,
        ]),
    Vector(
        id: "completion on a protected prompt",
        value: [
            "name": "completion on a protected prompt", "caller": "ada",
            "body": [
                "jsonrpc": "2.0", "id": 1, "method": "completion/complete",
                "params": ["ref": ["type": "ref/prompt", "name": "audit"], "argument": ["name": "a", "value": ""]],
            ],
            "status": 403,
        ]),
    Vector(
        id: "protected prompt",
        value: [
            "name": "protected prompt", "caller": "ada",
            "body": ["jsonrpc": "2.0", "id": 1, "method": "prompts/get", "params": ["name": "audit"]],
            "status": 403,
        ]),
    Vector(
        id: "protected prompt with the role",
        value: [
            "name": "protected prompt with the role", "caller": "boss",
            "body": ["jsonrpc": "2.0", "id": 1, "method": "prompts/get", "params": ["name": "audit"]],
            "status": 200,
        ]),
    Vector(
        id: "invalid UTF-8",
        value: [
            "name": "invalid UTF-8", "caller": "boss",
            "requestBase64":
                "eyJqc29ucnBjIjoiMi4wIiwiaWQiOjEsIm1ldGhvZCI6InRvb2xzL2NhbGwiLCJwYXJhbXMiOnsibmFtZSI6ImFkbf9pbiJ9fQ==",
            "status": 400,
        ]),
    Vector(
        id: "completion on a protected resource template",
        value: [
            "name": "completion on a protected resource template", "caller": "ada", "status": 403,
            "body": [
                "jsonrpc": "2.0", "id": 1, "method": "completion/complete",
                "params": [
                    "ref": ["type": "ref/resource", "uri": "todo://item/{id}"],
                    "argument": ["name": "id", "value": "1"],
                ],
            ],
        ]),
    Vector(
        id: "read of a protected resource template",
        value: [
            "name": "read of a protected resource template", "caller": "ada", "status": 403,
            "body": ["jsonrpc": "2.0", "id": 1, "method": "resources/read", "params": ["uri": "todo://item/7"]],
        ]),
    Vector(
        id: "a template serves another address",
        value: [
            "name": "a template serves another address", "caller": "ada", "status": 200,
            "body": ["jsonrpc": "2.0", "id": 1, "method": "resources/read", "params": ["uri": "doc://public"]],
        ]),
    Vector(
        id: "the static resource with the role",
        value: [
            "name": "the static resource with the role", "caller": "boss", "status": 200,
            "body": ["jsonrpc": "2.0", "id": 1, "method": "resources/read", "params": ["uri": "doc://secret"]],
        ]),
    Vector(
        id: "another spelling of a static resource: doc://secret/",
        value: [
            "name": "another spelling of a static resource: doc://secret/", "caller": "ada", "status": 403,
            "body": ["jsonrpc": "2.0", "id": 1, "method": "resources/read", "params": ["uri": "doc://secret/"]],
        ]),
    Vector(
        id: "another spelling of a static resource: doc://secret?x=1",
        value: [
            "name": "another spelling of a static resource: doc://secret?x=1", "caller": "ada", "status": 403,
            "body": ["jsonrpc": "2.0", "id": 1, "method": "resources/read", "params": ["uri": "doc://secret?x=1"]],
        ]),
    Vector(
        id: "another spelling of a static resource: doc://./secret",
        value: [
            "name": "another spelling of a static resource: doc://./secret", "caller": "ada", "status": 403,
            "body": ["jsonrpc": "2.0", "id": 1, "method": "resources/read", "params": ["uri": "doc://./secret"]],
        ]),
    Vector(
        id: "another spelling of a static resource: doc://../secret",
        value: [
            "name": "another spelling of a static resource: doc://../secret", "caller": "ada", "status": 403,
            "body": ["jsonrpc": "2.0", "id": 1, "method": "resources/read", "params": ["uri": "doc://../secret"]],
        ]),
    Vector(
        id: "another spelling of a static resource: doc:///secret",
        value: [
            "name": "another spelling of a static resource: doc:///secret", "caller": "ada", "status": 403,
            "body": ["jsonrpc": "2.0", "id": 1, "method": "resources/read", "params": ["uri": "doc:///secret"]],
        ]),
    Vector(
        id: "another spelling of a static resource: doc:/secret",
        value: [
            "name": "another spelling of a static resource: doc:/secret", "caller": "ada", "status": 403,
            "body": ["jsonrpc": "2.0", "id": 1, "method": "resources/read", "params": ["uri": "doc:/secret"]],
        ]),
    Vector(
        id: "another spelling of a static resource: doc:secret",
        value: [
            "name": "another spelling of a static resource: doc:secret", "caller": "ada", "status": 403,
            "body": ["jsonrpc": "2.0", "id": 1, "method": "resources/read", "params": ["uri": "doc:secret"]],
        ]),
    Vector(
        id: "another spelling of a static resource: doc://%2E/secret",
        value: [
            "name": "another spelling of a static resource: doc://%2E/secret", "caller": "ada", "status": 403,
            "body": ["jsonrpc": "2.0", "id": 1, "method": "resources/read", "params": ["uri": "doc://%2E/secret"]],
        ]),
]

@Test private func MCPVectors() async throws {
    let file: ZitadelJSON = [
        "rules": [
            "open": ["public": true],
            "plain": .null,
            "admin": ["roles": ["admin", "owner"]],
            "scoped": ["scopes": ["todos:delete"]],
            "strong": ["login": ["mfa": true]],
            "team": ["team": ["argument": "team_id"]],
            "broken": ["public": "yes"],
        ],
        "callers": [
            "ada": ["team": "acme", "roles": [], "scopes": [], "mfa": false],
            "boss": ["team": "acme", "roles": ["admin", "owner"], "scopes": ["todos:delete"], "mfa": true],
        ],
        "resources": [
            "doc://secret": ["roles": ["owner"]],
            "todo://secret": ["roles": ["owner"]],
        ],
        "prompts": ["audit": ["roles": ["owner"]]],
        "resourceTemplates": [
            "doc://{+path}": [:],
            "todo://item/{id}": ["roles": ["owner"]],
        ],
    ]
    let malformedRules: [ZitadelJSON] = [
        ["rols": ["a"]],
        ["public": "false"],
        ["roles": [""]],
        ["login": ["maxAgeSeconds": 0]],
        ["callers": []],
        ["callers": ["robot"]],
        ["public": true, "roles": ["a"]],
        "public",
        .null,
    ]
    var server = FixtureServer()
    server.tools = entries(file["rules"])
    for (index, rule) in malformedRules.enumerated() {
        server.tools.append(.init(name: "malformed\(index)", meta: broken(rule)))
    }
    server.resources = entries(file["resources"])
    server.prompts = entries(file["prompts"])
    for (uri, rule) in file["resourceTemplates"]?.object ?? ZitadelJSONObject() {
        server.templates.append(.init(name: uri, meta: rule.object?.keys.isEmpty == true ? nil : access(rule)))
    }
    let gate = try McpGate(server, callers: try #require(file["callers"]))
    for one in mcpCases {
        let body: Data
        if let encoded = one["requestBase64"]?.string {
            body = try #require(Data(base64Encoded: encoded))
        } else {
            body = Data((one["request"]?.string ?? one["body"]!.text()).utf8)
        }
        let response = try await gate.send(one["caller"]?.string, body)
        #expect(response.status == one["status"]?.int, "\(one["name"]!.text()) \(response.text)")
        let answer = response.text + (response.headers["www-authenticate"] ?? "")
        if let part = one["contains"]?.string { #expect(answer.contains(part), "\(one["name"]!.text())") }
    }
    var index = 0
    for _ in malformedRules {
        var params = ZitadelJSONObject([("name", .string("malformed\(index)"))])
        params["arguments"] = .object(ZitadelJSONObject())
        let status = try await gate.call("boss", "tools/call", params).status
        #expect(status == 500)
        index += 1
    }
}

/// A gate that also takes the tokens of the client of the fake issuer.
private func gate(
    _ server: FixtureServer, _ file: ZitadelJSON,
    _ change: (inout ZitadelMcpEndpointOptions) -> Void = { _ in }
) throws -> McpGate {
    try McpGate(server, callers: file["callers"]!) { options, issuer in
        options.audiences = [try ZitadelAudience(issuer.clientId), try ZitadelAudience(mcpURL)]
        change(&options)
    }
}

@Test private func keeps() async throws {
    let file = shared
    let server = FixtureServer(tools: entries(file["visibility"]?["entries"]), sessionId: "s1")
    for session in sessionCases {
        let built = try gate(server, file)
        _ = try await built.call(session["opener"]?.string, "tools/list")
        for one in try #require(session["requests"]?.array) {
            let method = one["method"]!.string!
            let status = try await built.call(
                one["caller"]?.string, method,
                method == "tools/call" ? ZitadelJSONObject([("name", "plain")]) : ZitadelJSONObject(),
                headers: ["mcp-session-id": "s1"]
            ).status
            #expect(status == one["status"]?.int, "\(session["name"]!.text()) \(one.text())")
        }
    }
}

@Test private func answersThatReadsWithStatus() async throws {
    let file = shared
    let uris = try #require(file["uris"])
    var server = FixtureServer(resources: entries(uris["resources"]))
    server.templates = try #require(uris["templates"]?.array).map { .init(name: $0.string!) }
    let built = try gate(server, file)
    for one in uriCases {
        let status = try await built.call(
            one["caller"]?.string, "resources/read", ZitadelJSONObject([("uri", one["uri"]!)])
        ).status
        #expect(status == one["status"]?.int, "URI \(one.value.text())")
    }
}

@Test private func refusesAListWithoutAToken() async throws {
    let file = shared
    let one = try #require(file["noAnonymousListing"])
    let server = FixtureServer(tools: entries(file["visibility"]?["entries"]))
    let built = try gate(server, file) { $0.anonymousListing = false }
    #expect(try await built.call(nil, one["method"]!.string!).status == one["status"]?.int)
}

@Test private func answersThePreflightOfAtForWithStatus() async throws {
    let file = shared
    let server = FixtureServer(tools: entries(file["visibility"]?["entries"]))
    for one in addressCases {
        let resource = try ZitadelResourceUrl(one["resource"]!.string!)
        let built = try gate(server, file) {
            $0.resourceURL = resource
            $0.origins = one["allowed"]!.strings!
        }
        var head = ZitadelHeaders()
        head.set("host", one["host"]!.string!)
        head.set("origin", one["origin"]!.string!)
        head.set("access-control-request-method", "POST")
        let answer = await built.endpoint.fetch(
            ZitadelHttpRequest(method: "OPTIONS", url: resource.value, headers: head))
        #expect(answer.status == one["status"]?.int, "\(one.value.text())")
    }
}

@Test private func answersOfCallerOnASessionOfOpenerWithStatus() async throws {
    let file = shared
    let server = FixtureServer(tools: entries(file["visibility"]?["entries"]), sessionId: "s1")
    for one in streamCases {
        let built = try gate(server, file)
        _ = try await built.call(one["opener"]?.string, "tools/list")
        var head = ZitadelHeaders()
        head.set("mcp-session-id", "s1")
        head.set("accept", "text/event-stream")
        if let caller = one["caller"]?.string {
            let team = file["callers"]![caller]!["team"]!
            head.set(
                "authorization",
                "Bearer \(try await built.issuer.token(ZitadelJSONObject([("sub", .string(caller)), ("urn:zitadel:iam:user:resourceowner:id", team)])))"
            )
        }
        let status = await built.endpoint.fetch(
            ZitadelHttpRequest(method: one["method"]!.string!, url: mcpURL, headers: head)
        ).status
        #expect(status == one["status"]?.int, "\(one.value.text())")
    }
}

private func todoServer() -> FixtureServer {
    var server = FixtureServer()
    server.tools = [
        entry("open", ["public": true]), entry("plain"), entry("admin", ["roles": ["admin"]]),
        entry("both", ["roles": ["admin", "owner"]]),
        entry("scoped", ["scopes": ["todos:delete"]]), entry("own_team", ["team": ["argument": "team_id"]]),
        entry("strong", ["login": ["mfa": true]]), entry("broken", ["nonsense": true]),
    ]
    server.resources = [entry("todo://archive", ["roles": ["admin"]])]
    server.templates = [entry("todo://{id}")]
    return server
}

/// The endpoint over `todoServer()`.
private func todo(
    _ change: (inout ZitadelMcpEndpointOptions) throws -> Void = { _ in }
) throws -> McpApp {
    try McpApp(todoServer()) { options, _ in try change(&options) }
}

private func hard(
    _ handler: any ZitadelMcpHandler = hardServer(),
    _ change: (inout ZitadelMcpEndpointOptions) throws -> Void = { _ in }
) throws -> McpApp {
    try McpApp(handler) { options, _ in try change(&options) }
}

private func challenge(_ response: ZitadelHttpResponse) -> String {
    response.headers["www-authenticate"] ?? ""
}

private struct Verdict: ZitadelDecider {
    let answers: Set<ZitadelSubject.Kind> = [.role, .scope]
    var allowed = true
    var failure: (any Error)?
    func decide(_ questions: [ZitadelQuestion]) async throws -> [ZitadelAnswer] {
        if let failure { throw failure }
        return questions.map { _ in ZitadelAnswer(allowed: allowed) }
    }
}

@Suite private struct TheDeciderOfTheApplicationAnswersTheRolesAndScopesOfACall {
    @Test func refusesARoleTheDeciderRefuses() async throws {
        let app = try McpApp(todoServer(), decider: Verdict(allowed: false))
        #expect(try await app.call("admin", adminInTeam).status == 403)
    }

    @Test func refusesAScopeTheDeciderRefuses() async throws {
        let app = try McpApp(todoServer(), decider: Verdict(allowed: false))
        let response = try await app.call("scoped", ["scope": "todos:delete"])
        #expect(response.status == 403)
        #expect(challenge(response).contains(#"error="insufficient_scope""#))
    }

    @Test func allowsARoleTheDeciderAllowsEvenWhenTheTokenLacksIt() async throws {
        let app = try McpApp(todoServer(), decider: Verdict(allowed: true))
        #expect(try await app.call("admin", inTeam).status == 200)
    }

    @Test func answers503WhenTheDeciderIsUnavailable() async throws {
        let app = try McpApp(todoServer(), decider: Verdict(failure: ZitadelAuthError(.serverUnavailable)))
        #expect(try await app.call("admin", adminInTeam).status == 503)
    }

    @Test(arguments: [("initialize", [:] as ZitadelJSON), ("tools/list", [:] as ZitadelJSON)])
    func refusesAnEndpointScopeTheDeciderRefusesOf(_ method: String, _ params: ZitadelJSON) async throws {
        let app = try McpApp(todoServer(), { options, _ in options.scopes = [try ZitadelScope("mcp")] },
            decider: Verdict(allowed: false))
        let response = try await app.request(method, params, ["scope": "mcp"])
        #expect(response.status == 403)
        #expect(challenge(response).contains(#"error="insufficient_scope""#))
    }

    @Test func refusesAPublicEntryWhenTheDeciderRefusesTheEndpointScope() async throws {
        let app = try McpApp(todoServer(), { options, _ in options.scopes = [try ZitadelScope("mcp")] },
            decider: Verdict(allowed: false))
        #expect(try await app.call("open", ["scope": "mcp"]).status == 403)
    }

    @Test func allowsAnEndpointScopeTheDeciderAllowsEvenWhenTheTokenLacksIt() async throws {
        let app = try McpApp(todoServer(), { options, _ in options.scopes = [try ZitadelScope("mcp")] },
            decider: Verdict(allowed: true))
        #expect(try await app.call("plain", [:]).status == 200)
    }

    @Test func answers503WhenTheDeciderIsUnavailableForAnEndpointScope() async throws {
        let app = try McpApp(todoServer(), { options, _ in options.scopes = [try ZitadelScope("mcp")] },
            decider: Verdict(failure: ZitadelAuthError(.serverUnavailable)))
        #expect(try await app.request("initialize", [:], ["scope": "mcp"]).status == 503)
    }
}

@Suite private struct Configuration {
    @Test(arguments: ["metadataUrl", "bodyLimit", "callers", "origins"])
    func refusesToStartWithAWrong(_ field: String) {
        #expect {
            _ = try todo { options in
                if field == "metadataUrl" { options.metadataURL = "https://other.example/x" }
                if field == "bodyLimit" { options.bodyLimit = 1 }
                if field == "callers" { options.callers = [] }
                if field == "origins" { options.origins = ["not an origin"] }
            }
        } throws: {
            ($0 as? ZitadelAuthError)?.field == field
        }
    }

    @Test func refusesAPlainResourceAddress() {
        #expect { try ZitadelResourceUrl("http://mcp.example.com") } throws: {
            ($0 as? ZitadelAuthError)?.field == "resourceUrl"
        }
    }
}

@Suite private struct DiscoveryDocumentsAndHosts {
    @Test func servesItsMetadataWithTheScopesOfTheRules() async throws {
        let response = try await todo().http(
            "GET", url: "https://mcp.example.com/.well-known/oauth-protected-resource/mcp")
        let body = try ZitadelJSON.parse(response.body)
        #expect(body["resource"]?.string == mcpURL)
        #expect(body["scopes_supported"]?.strings == ["todos:delete"])
    }

    @Test func refusesAnotherHostAndFindsNoStreamForAGETWithoutAToken() async throws {
        let inner = todoServer()
        let app = try McpApp(
            ClosureMcpHandler { request, authInfo in
                if request.method == "GET" { return ZitadelHttpResponse(status: 405) }
                return try await inner.fetch(request, authInfo: authInfo)
            })
        #expect(try await app.request("ping", headers: ["host": "evil.example"]).status == 421)
        #expect(try await app.http("GET").status == 405)
    }

    @Test(arguments: [
        (mcpURL, "mcp.example.com:443", 200), ("https://mcp.example.com:443/mcp", "mcp.example.com", 200),
        ("http://localhost:80/mcp", "localhost", 200), ("http://[::1]:80/mcp", "[::1]", 200),
        ("http://[::1]/mcp", "[::1]:80", 200), (mcpURL, "mcp.example.com:80", 421),
        (mcpURL, "mcp.example.com:8443", 421),
    ])
    func servesToTheHostWith(_ resourceURL: String, _ host: String, _ status: Int) async throws {
        let app = try hard { $0.resourceURL = try ZitadelResourceUrl(resourceURL) }
        let response = try await app.http(
            "POST", headers: ["host": host], body: message("tools/list"), url: resourceURL)
        #expect(response.status == status)
    }

    @Test func takesATokenForThePortlessFormOfAnAddressWithTheDefaultPort() async throws {
        let app = try hard {
            $0.resourceURL = try ZitadelResourceUrl("https://mcp.example.com:443/mcp")
            $0.audiences = nil
        }
        #expect(try await app.request("ping", [:], ["aud": .string(mcpURL)]).status == 200)
    }

    @Test(arguments: [(["other"], mcpURL, 401), (["other"], "other", 200)])
    func aCustomListOfAudiencesReplacesTheAddress(
        _ listed: [String], _ audience: String, _ status: Int
    ) async throws {
        let audiences = try listed.map { try ZitadelAudience($0) }
        let app = try hard { $0.audiences = audiences }
        #expect(try await app.request("ping", [:], ["aud": .string(audience)]).status == status)
    }

    @Test func keepsTheAddressAsTheAudienceOfAnEmptyList() async throws {
        let app = try hard { $0.audiences = [] }
        #expect(try await app.request("ping", [:], ["aud": .string(mcpURL)]).status == 200)
    }

    @Test func takesAConfiguredHostWithTheDefaultPort() async throws {
        let app = try hard { $0.hosts = ["Other.example:443"] }
        #expect(try await app.request("tools/list", headers: ["host": "other.example"]).status == 200)
    }
}

/// A verifier that reads a token of a nextgen server without a team claim.
private struct TeamlessVerifier: ZitadelTokenVerifier {
    func verify(_ token: ZitadelAccessToken, expecting: ZitadelExpectation) async throws -> ZitadelPrincipal {
        try ZitadelV5Dialect().principal(
            ZitadelClaims([("sub", "u"), ("sid", "s"), ("roles", ["admin"])]), token: token)
    }
}

private let machine: ZitadelJSON = ["sub": "s", "client_id": "s", "sid": nil, "auth_time": nil]

private let bothInTeam: ZitadelJSON = [
    "urn:zitadel:iam:user:resourceowner:id": "t",
    "urn:zitadel:iam:org:project:roles": ["admin": ["t": "x"], "owner": ["t": "x"]],
]

@Suite private struct Gate {
    @Test func letsAnybodyListAndCallPublicTools() async throws {
        let app = try todo()
        #expect(try await app.request("tools/list").status == 200)
        #expect(try await app.call("open").text.contains("open by nobody"))
    }

    @Test func givesTheToolItsCaller() async throws {
        #expect(try await todo().call("plain", [:]).text.contains("plain by user-1"))
    }

    @Test(
        arguments: [
            ("plain", nil, [:], 401), ("unknown", nil, [:], 401), ("unknown", [:], [:], 403), ("admin", [:], [:], 403),
            ("admin", adminInTeam, [:], 200), ("both", adminInTeam, [:], 403), ("both", bothInTeam, [:], 200),
            ("scoped", [:], [:], 403),
            ("scoped", ["scope": "todos:delete"], [:], 200),
            ("own_team", inTeam, ["team_id": "other"], 403), ("own_team", inTeam, ["team_id": "t"], 200),
            ("strong", [:], [:], 401), ("strong", ["amr": ["mfa"]], [:], 200), ("broken", [:], [:], 500),
            ("plain", machine, [:], 403), ("plain", ["aud": "other"], [:], 401),
        ] as [(String, ZitadelJSON?, ZitadelJSON, Int)])
    func answersWithAndBy(_ name: String, _ claims: ZitadelJSON?, _ arguments: ZitadelJSON, _ status: Int) async throws {
        #expect(try await todo().call(name, claims, arguments).status == status)
    }

    @Test func namesTheMissingScopeAndTheNeededLoginInTheChallenge() async throws {
        let app = try todo()
        #expect(challenge(try await app.call("scoped")).contains(#"scope="todos:delete""#))
        #expect(
            challenge(try await app.call("strong", [:]))
                .contains(#"error="insufficient_user_authentication", acr_values="mfa""#))
        #expect(try await app.call("admin", [:]).headers["www-authenticate"] == nil)
    }

    @Test(
        arguments: [("plain", nil, 401), ("scoped", [:], 403), ("plain", ["aud": "other"], 401)]
            as [(String, ZitadelJSON?, Int)])
    func refusesWithByAnEmptyBody(_ name: String, _ claims: ZitadelJSON?, _ status: Int) async throws {
        let response = try await todo().call(name, claims)
        #expect(response.status == status)
        #expect(response.text.isEmpty)
    }

    @Test func appliesTheRuleOfAResource() async throws {
        #expect(try await todo().request("resources/read", ["uri": "todo://archive"], [:]).status == 403)
    }

    @Test func refusesAnUnknownMethodThatNamesAnEntry() async throws {
        #expect(try await todo().request("tools/run", ["name": "plain"], [:]).status == 403)
    }

    @Test func refusesABatch() async throws {
        #expect(try await todo().http("POST", body: "[\(message("ping"))]").status == 400)
    }

    @Test(arguments: [
        (#"{"method":"ping","method":"tools/call"}"#, 400),
        (#"{"a":""# + String(repeating: "x", count: 70_000) + #""}"#, 413), ("[]", 400),
    ])
    func refusesTheBody(_ body: String, _ status: Int) async throws {
        let app = try todo { $0.bodyLimit = 64 * 1024 }
        #expect(try await app.http("POST", body: body).status == status)
    }

    @Test func refusesATokenThatIsBoundToAKeyWithoutAChecker() async throws {
        #expect(try await todo().http("GET", claims: ["cnf": ["jkt": "x"]]).status == 401)
    }

    @Test func asksEveryChecker() async throws {
        struct Refusing: ZitadelProofChecker {
            let seen: Box<[String]>
            var bindsKey: Bool { false }
            func check(_ request: ZitadelHttpRequest, claims: ZitadelClaims) async throws -> ZitadelHeaders {
                seen.change { $0.append(claims["sub"]?.string ?? "") }
                throw ZitadelAuthError(.proofInvalid)
            }
        }
        let seen = Box<[String]>([])
        let app = try todo { $0.proofs = [Refusing(seen: seen)] }
        #expect(try await app.http("GET", claims: [:]).status == 401)
        #expect(seen.value == ["user-1"])
    }

    @Test(arguments: [false, true])
    func givesTheToolNoRolesFor(_ nextgen: Bool) async throws {
        let seen = Box<[Bool]>([])
        let handler = ClosureMcpHandler { _, authInfo in
            let principal = authInfo?.principal
            seen.change { found in
                found.append(principal.map { one in !one.roles().contains { one.holds($0) } } == true)
            }
            return .json([:])
        }
        let app = try hard(handler) { if nextgen { $0.verifier = TeamlessVerifier() } }
        _ = try await app.request("ping", [:], ["urn:zitadel:iam:org:project:roles": adminRole])
        #expect(seen.value == [true])
    }

    @Test func refusesABoundTokenWhenNoCheckerBindsKeys() async throws {
        struct Loose: ZitadelProofChecker {
            var bindsKey: Bool { false }
            func check(_ request: ZitadelHttpRequest, claims: ZitadelClaims) async throws -> ZitadelHeaders {
                ZitadelHeaders()
            }
        }
        // The fake issuer leaves a `null` claim out, so the token is signed here.
        let signer = zitadelFakeSigner()
        let issuer = ZitadelFakeIssuer(signer: signer)
        let auth = try ZitadelAuth(
            issuer.config(), options: ZitadelAuthOptions(services: issuer.services, dialect: ZitadelV4Dialect()))
        var options = ZitadelMcpEndpointOptions(resourceURL: try ZitadelResourceUrl(mcpURL))
        options.audiences = [try ZitadelAudience(issuer.clientId)]
        options.proofs = [Loose()]
        let endpoint = try ZitadelMcpEndpoint(auth, hardServer(), options)
        let now = Int(issuer.clock.now().timeIntervalSince1970)
        let token = try await ZitadelJwt(clock: issuer.clock).sign(
            .object(
                ZitadelJSONObject([
                    ("iss", .string(issuer.issuer)), ("aud", .string(issuer.clientId)), ("sub", "user-1"),
                    ("sid", "s"), ("auth_time", ZitadelJSON(now)), ("iat", ZitadelJSON(now)),
                    ("exp", ZitadelJSON(now + 300)), ("cnf", .null),
                ])), signer: signer, header: ZitadelJSONObject([("typ", "at+jwt")]))
        var head = ZitadelHeaders()
        head.set("authorization", "Bearer \(token)")
        let response = await endpoint.fetch(
            ZitadelHttpRequest(
                method: "POST", url: mcpURL, headers: head,
                body: Data(message("tools/call", ["name": "plain"]).utf8)))
        #expect(response.status == 401)
    }
}

@Suite private struct AResourceAddressMustBeInNormalForm {
    @Test func appliesEveryRuleOfBothFormsOfAURI() async throws {
        #expect(try await todo().request("resources/read", ["uri": "todo://arch\tive"], [:]).status == 403)
    }

    @Test(arguments: ["https://files.example/public/../secret", "https://files.example/public/%2e%2e/secret"])
    func refusesAURIThatIsNotWrittenAsItIsServed(_ uri: String) async throws {
        let app = try hard()
        #expect(try await app.request("resources/read", ["uri": .string(uri)], [:]).status == 403)
        #expect(try await app.request("resources/subscribe", ["uri": .string(uri)], [:]).status == 403)
    }
}

@Suite private struct TheRulesAreReadOnceAndAgainAfterAChange {
    @Test func listsTheRulesAsTheCallerWhenTheyDifferPerCaller() async throws {
        let seen = Box<[String]>([])
        let inner = todoServer()
        let app = try hard(
            ClosureMcpHandler { request, authInfo in
                seen.change { $0.append(authInfo?.clientId ?? "") }
                return try await inner.fetch(request, authInfo: authInfo)
            }
        ) { $0.rulesPerRequest = true }
        _ = try await app.call("plain", ["client_id": "agent"])
        #expect(seen.value == Array(repeating: "agent", count: 5))
    }

    @Test func readsTheRulesAgainAfterListChanged() async throws {
        let lists = Box(0)
        let announce = Box(false)
        let app = try hard(
            ClosureMcpHandler { request, _ in
                let asked = try ZitadelJSON.parse(request.body)
                if asked["method"]?.string != "tools/call" {
                    lists.change { $0 += 1 }
                    return .json([
                        "jsonrpc": "2.0", "id": asked["id"] ?? .null, "result": ["tools": [["name": "a"]]],
                    ])
                }
                if !announce.value { return .json([:]) }
                var headers = ZitadelHeaders()
                headers.set("content-type", "text/event-stream")
                let text = "data: {\"method\":\"notifications/tools/list_changed\"}\n\n"
                return ZitadelHttpResponse(status: 200, headers: headers, body: Data(text.utf8))
            })
        _ = try await app.call("a", [:])
        _ = try await app.call("a", [:])
        let once = lists.value
        announce.change { $0 = true }
        _ = try await app.call("a", [:])
        _ = try await app.call("a", [:])
        #expect(lists.value == once * 2)
    }
}

@Suite private struct SubscriptionsAndCallersWithoutAToken {
    @Test(arguments: [(["todo://archive"], 403), (["nothing://x"], 403), ([1], 400)] as [(ZitadelJSON, Int)])
    func appliesTheRuleOfEachResourceIn(_ uris: ZitadelJSON, _ status: Int) async throws {
        let params: ZitadelJSON = ["notifications": ["resourceSubscriptions": uris]]
        #expect(try await todo().request("subscriptions/listen", params, [:]).status == status)
    }
}

private func subscriptionList(_ count: Int) -> ZitadelJSON {
    ["notifications": ["resourceSubscriptions": .array((0..<count).map { .string("note://x/\($0)") })]]
}

@Suite private struct SubscriptionBatchSize {
    @Test func acceptsNineteenSubscriptionsInOneCall() async throws {
        #expect(try await hard().request("subscriptions/listen", subscriptionList(19), [:]).status == 200)
    }

    @Test func refusesTwentySubscriptionsInOneCall() async throws {
        #expect(try await hard().request("subscriptions/listen", subscriptionList(20), [:]).status == 400)
    }
}

/// A resource that only owners read, next to a public template that matches every address.
private func exact() -> FixtureServer {
    FixtureServer(
        resources: ["https://files.example/admin", "note://files.example/admin"].map {
            entry($0, ["roles": ["owner"]])
        },
        templates: [entry("{+uri}", ["public": true])])
}

private func vault(_ extra: [String] = []) -> FixtureServer {
    FixtureServer(
        resources: (["note://vault"] + extra).map { entry($0, ["roles": ["admin"]]) },
        templates: [entry("note://{+path}")])
}

private func read(_ app: McpApp, _ uri: String, _ claims: ZitadelJSON? = [:]) async throws -> Int {
    try await app.request("resources/read", ["uri": .string(uri)], claims).status
}

@Suite private struct ATemplateDoesNotBypassTheRuleOfAResource {
    @Test(arguments: ["note://payroll?x", "note://payroll#x"])
    func appliesTheRuleOfTheTemplateThatTheSDKMatchesTo(_ uri: String) async throws {
        #expect(try await read(hard(), uri, nil) == 401)
        #expect(try await read(hard(), uri) == 403)
    }

    @Test(arguments: [
        "https://files.example./admin", "https://user@files.example/admin", "https://user:pw@files.example/admin",
        "https://files.example:443/admin", "https://u%2Fx@files.example.:443/admin", "note://files.example./admin",
        "note://user@files.example/admin", "note://user:pw@files.example./admin",
    ])
    func doesNotLetASpellingStepAroundTheRuleOfOneResource(_ uri: String) async throws {
        let app = try hard(exact())
        for method in ["resources/read", "resources/subscribe"] {
            let params: ZitadelJSON = ["uri": .string(uri)]
            #expect(try await app.request(method, params).status == 401)
            #expect(try await app.request(method, params, [:]).status == 403)
        }
    }

    @Test(arguments: [
        "https://other.example./admin", "https://user@files.example/open", "note://other.example/admin",
    ])
    func stillServesByTheTemplate(_ uri: String) async throws {
        #expect(try await read(hard(exact()), uri) == 200)
    }

    @Test(arguments: [
        "note://vault", "note://va\nult", "note://vault?x", "note://vault/", "note://vault//", "note://vault#x",
        "note://x/../vault", "note://vault/.", "note:////vault", "note://a//b", "note://%76ault", "note://./vault",
        "note://../vault", "note://%2E/vault", "NOTE://vault",
    ])
    func doesNotReadTheAdminResourceAs(_ uri: String) async throws {
        #expect(try await read(hard(vault()), uri) == 403)
    }

    @Test func readsAnotherResourceOfTheTemplate() async throws {
        #expect(try await read(hard(vault()), "note://shelf/1?page=2") == 200)
    }

    @Test(arguments: ["note://x/a%20b", "note://x/%C3%A9", "note://x/%c3%a9"])
    func doesNotReadAnAdminResourceByTheEncodedAddress(_ uri: String) async throws {
        #expect(try await read(hard(vault(["note://x/a b", "note://x/é"])), uri) == 403)
    }
}

private func typed() -> FixtureServer {
    FixtureServer(tools: [
        FixtureServer.Entry(
            name: "typed",
            schema: [
                "type": "object",
                "properties": ["city": ["type": "object", "properties": ["zip": ["type": "string"]]]],
            ])
    ])
}

@Suite private struct TheNamedEntryIsTheOneThatIsChecked {
    @Test func doesNotLetParamsRefReplaceTheNamedEntry() async throws {
        let ref: ZitadelJSON = ["type": "ref/prompt", "name": "ask"]
        let app = try hard()
        #expect(try await app.request("tools/call", ["name": "admin", "ref": ref], [:]).status == 403)
        #expect(try await app.request("resources/read", ["uri": "note://x", "ref": ref], [:]).status == 403)
    }

    @Test(arguments: [["City": [:]], ["city": ["ZIP": "1"]]] as [ZitadelJSON])
    func refusesArgumentsInAnotherLetterCase(_ arguments: ZitadelJSON) async throws {
        #expect(try await hard(typed()).call("typed", [:], arguments).status == 400)
    }
}

private let exposed = "Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce"
private let allowed =
    "Authorization, Content-Type, Accept, DPoP, Last-Event-ID, Mcp-Session-Id, "
    + "Mcp-Protocol-Version, Mcp-Method, Mcp-Name"

private func preflight(_ app: McpApp, _ origin: String, _ requested: String? = nil) async throws
    -> ZitadelHttpResponse
{
    var headers = ["origin": origin, "access-control-request-method": "POST"]
    headers["access-control-request-headers"] = requested
    return try await app.http("OPTIONS", headers: headers)
}

@Suite private struct AnotherSiteIsRefused {
    @Test(arguments: ["https://evil.example", "null", "http://mcp.example.com"])
    func refusesTheOrigin(_ origin: String) async throws {
        #expect(try await hard().request("tools/list", headers: ["origin": origin]).status == 403)
    }

    @Test func takesItsOwnOriginAndTheConfiguredOnes() async throws {
        let origin = "https://mcp.example.com"
        #expect(try await hard().request("tools/list", headers: ["origin": origin]).status == 200)
        let other = try hard { $0.origins = ["https://app.example"] }
        for one in ["https://app.example", origin] {
            let answer = try await other.request("tools/list", headers: ["origin": one])
            #expect(answer.status == 200)
            #expect(answer.headers["access-control-allow-origin"] == one)
        }
    }

    @Test(
        arguments: [
            (["https://app.example:443"], "https://app.example"),
            (["https://app.example"], "https://app.example:443"),
            (["http://app.example:80"], "http://app.example"), ([], "https://mcp.example.com:443"),
        ] as [([String], String)])
    func takesWithOriginsTheOrigin(_ origins: [String], _ origin: String) async throws {
        let app = try hard { $0.origins = origins }
        let answer = try await app.request("tools/list", headers: ["origin": origin])
        #expect(answer.status == 200)
        #expect(answer.headers["access-control-allow-origin"] == origin)
    }

    @Test(arguments: [
        "https://mcp.example.com:8443", "https://user@mcp.example.com", "https://mcp.example.com/path",
        "https://mcp.example.com/",
    ])
    func refusesTheOtherSpellingOfItsOrigin(_ origin: String) async throws {
        #expect(try await hard().request("tools/list", headers: ["origin": origin]).status == 403)
    }

    @Test func allowsTheParameterHeadersThatTheBrowserAsksForAndNoOthers() async throws {
        let answer = try await preflight(
            hard(), "https://mcp.example.com",
            "content-type, mcp-param-region, x-evil, Mcp-Param-Tenant-Id, mcp-param-, mcp-param-a b")
        #expect(
            answer.headers["access-control-allow-headers"]
                == "\(allowed), mcp-param-region, Mcp-Param-Tenant-Id")
    }

    @Test func answersThePreflightOfAnAllowedOriginItselfWithoutAToken() async throws {
        let seen = Box<[String]>([])
        let app = try hard(
            ClosureMcpHandler { request, _ in
                seen.change { $0.append(request.method) }
                return ZitadelHttpResponse(status: 200)
            })
        let answer = try await preflight(app, "https://mcp.example.com")
        #expect(answer.status == 204)
        let want = [
            "access-control-allow-origin": "https://mcp.example.com",
            "access-control-allow-methods": "GET, POST, DELETE", "access-control-allow-headers": allowed,
            "access-control-expose-headers": exposed, "access-control-max-age": "600", "vary": "Origin",
        ]
        #expect(Dictionary(answer.headers.map { ($0.0.lowercased(), $0.1) }) { $1 } == want)
        #expect(try await preflight(app, "https://evil.example").status == 403)
        #expect(seen.value.isEmpty)
    }

    @Test(arguments: [("tools/list", 200), ("logging/setLevel", 401)])
    func letsABrowserOfAnAllowedOriginReadTheAnswerOf(_ method: String, _ status: Int) async throws {
        let app = try hard { $0.origins = ["https://app.example"] }
        let response = try await app.request(method, headers: ["origin": "https://app.example"])
        #expect(response.status == status)
        #expect(response.headers["access-control-allow-origin"] == "https://app.example")
        #expect(response.headers["access-control-expose-headers"] == exposed)
        #expect(response.headers["vary"]?.contains("Origin") == true)
    }
}

private let refusedCalls: [(String, ZitadelJSON, ZitadelJSON?)] = [
    ("logging/setLevel", [:], nil), ("tools/call", ["name": "plain"], nil),
    ("tools/call", ["name": "plain"], ["aud": "other"]),
]

@Suite private struct TheChallengeNamesTheScopes {
    @Test(arguments: refusedCalls + [("tools/call", ["name": "scoped"], nil)])
    func namesTheScopesInThe401Of(_ method: String, _ params: ZitadelJSON, _ claims: ZitadelJSON?) async throws {
        let app = try hard { $0.scopes = [try ZitadelScope("mcp")] }
        let response = try await app.request(method, params, claims)
        #expect(response.status == 401)
        #expect(challenge(response).contains(#"scope="mcp"#))
    }

    @Test(arguments: refusedCalls)
    func namesTheScopesOfTheRulesInThe401Of(_ method: String, _ params: ZitadelJSON, _ claims: ZitadelJSON?) async throws {
        let response = try await hard().request(method, params, claims)
        #expect(response.status == 401)
        #expect(challenge(response).contains(#"scope="todos:delete""#))
    }
}

/// A cache that cannot reach the sessions.
private struct SessionlessCache: ZitadelCache {
    let inner: ZitadelMemoryCache
    struct Down: Error {}

    func get(_ key: String) async throws -> String? {
        if key.contains("session") { throw Down() }
        return try await inner.get(key)
    }

    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws {
        if key.contains("session") { throw Down() }
        try await inner.put(key, value, lifeSeconds: lifeSeconds)
    }

    func addIfAbsent(_ key: String, lifeSeconds: Int) async throws -> Bool {
        try await inner.addIfAbsent(key, lifeSeconds: lifeSeconds)
    }
    func addWithinLimit(_ key: String, lifeSeconds: Int, quota: ZitadelQuota) async throws
        -> ZitadelAddOutcome
    {
        try await inner.addWithinLimit(key, lifeSeconds: lifeSeconds, quota: quota)
    }
}

private func opened(_ claims: ZitadelJSON? = nil) async throws -> McpApp {
    let app = try hard(sessionful())
    _ = try await app.request("initialize", [:], claims)
    return app
}

private func ping(_ app: McpApp, _ user: String?) async throws -> Int {
    let claims: ZitadelJSON? = user.map { ["sub": .string($0)] }
    return try await app.request("ping", [:], claims, headers: ["mcp-session-id": "s1"]).status
}

@Suite private struct ASessionBelongsToOneCaller {
    @Test func refusesASessionWhenTheCacheFails() async throws {
        let app = try McpApp(
            sessionful(),
            services: {
                $0.cache = SessionlessCache(inner: ZitadelMemoryCache(clock: $0.clock))
            })
        #expect(try await app.http("GET", claims: [:]).status == 503)
        #expect(try await app.http("GET", claims: [:], headers: ["mcp-session-id": "s1"]).status == 503)
    }

    @Test(arguments: ["GET", "DELETE"])
    func givesASessionToItsUserOnlyFor(_ method: String) async throws {
        let app = try await opened(["sub": "alice"])
        func use(_ claims: ZitadelJSON?, _ id: String = "s1") async throws -> Int {
            try await app.http(method, claims: claims, headers: ["mcp-session-id": id]).status
        }
        #expect(try await use(["sub": "alice"]) == 200)
        #expect(try await use(["sub": "bob"]) == 404)
        #expect(try await use(["sub": "alice"], "other") == 404)
        #expect(try await use(nil) == 404)
    }

    @Test func refusesAnotherClientOfTheSameUser() async throws {
        let app = try await opened(["sub": "alice", "client_id": "first"])
        func use(_ client: String) async throws -> Int {
            try await app.request(
                "ping", [:], ["sub": "alice", "client_id": .string(client)], headers: ["mcp-session-id": "s1"]
            ).status
        }
        #expect(try await use("first") == 200)
        #expect(try await use("second") == 404)
        #expect(try await use("first") == 200)
    }

    @Test func refusesAnotherScopeOfTheSameUserAndClient() async throws {
        let app = try await opened(["sub": "alice", "client_id": "first", "scope": "a"])
        func use(_ scope: String) async throws -> Int {
            try await app.request(
                "ping", [:], ["sub": "alice", "client_id": "first", "scope": .string(scope)],
                headers: ["mcp-session-id": "s1"]
            ).status
        }
        #expect(try await use("a") == 200)
        #expect(try await use("a b") == 404)
        #expect(try await use("a") == 200)
    }

    @Test func hidesTheSessionOfAUserFromACallerWithoutAToken() async throws {
        #expect(try await ping(opened(["sub": "alice"]), nil) == 404)
    }

    @Test func keepsASessionWithoutATokenForCallersWithoutOne() async throws {
        #expect(try await ping(opened(), nil) == 200)
    }

    @Test func givesASessionWithoutATokenToTheFirstCallerWithOne() async throws {
        let app = try await opened()
        #expect(try await ping(app, "alice") == 200)
        #expect(try await ping(app, "bob") == 404)
        #expect(try await ping(app, nil) == 404)
        #expect(try await ping(app, "alice") == 200)
    }

    @Test func givesItToOnlyOneOfTwoCallersAtTheSameTime() async throws {
        let app = try await opened()
        async let alice = ping(app, "alice")
        async let bob = ping(app, "bob")
        #expect(try await [alice, bob].sorted() == [200, 404])
    }

    @Test func keepsTheClaimAgainstACallerWithoutATokenAtTheSameTime() async throws {
        let app = try await opened()
        async let alice = ping(app, "alice")
        async let nobody = ping(app, nil)
        _ = try await (alice, nobody)
        #expect(try await ping(app, nil) == 404)
        #expect(try await ping(app, "alice") == 200)
    }

    @Test func doesNotGiveItToACallerThatTheGateRefuses() async throws {
        let app = try await opened()
        let refused = try await app.request("ping", [:], machine, headers: ["mcp-session-id": "s1"])
        #expect(refused.status == 403)
        #expect(try await ping(app, nil) == 200)
    }

    @Test func neverReadsTheRulesInASessionThatTheCallerDoesNotOwn() async throws {
        let used = Box<[String?]>([])
        let app = try hard(
            ClosureMcpHandler { request, _ in
                used.change { $0.append(request.headers["mcp-session-id"]) }
                return ZitadelHttpResponse(status: 400)
            })
        _ = try await app.request(
            "tools/call", ["name": "plain"], [:], headers: ["mcp-session-id": "of-another"])
        #expect(!used.value.contains("of-another"))
    }

    @Test func answers404ForASessionThatAStatefulTransportDoesNotKnow() async throws {
        let response = try await hard(sessionful()).request(
            "tools/call", ["name": "plain"], [:], headers: ["mcp-session-id": "expired"])
        #expect(response.status == 404)
    }
}

@Test private func refusesARoleRuleWhenTheCallerHasNoActiveTeam() async throws {
    let app = try hard { $0.verifier = TeamlessVerifier() }
    #expect(try await app.call("admin", [:]).status == 403)
}

@Test private func answersACallThroughAStatefulTransport() async throws {
    var server = todoServer()
    server.sessionId = "sess-1"
    let app = try McpApp(server)
    _ = try await app.request("initialize", [:], [:])
    let answer = try await app.request(
        "tools/call", ["name": "plain"], [:], headers: ["mcp-session-id": "sess-1"])
    #expect(answer.status == 200)
    #expect(answer.text.contains("plain by user-1"))
}

@Test private func letsAClientLogInWithoutANewSessionOfTheSDKTransport() async throws {
    var server = hardServer()
    server.sessionId = "s1"
    let app = try McpApp(server)
    _ = try await app.request("initialize")
    func call(_ claims: ZitadelJSON?) async throws -> ZitadelHttpResponse {
        try await app.request("tools/call", ["name": "plain"], claims, headers: ["mcp-session-id": "s1"])
    }
    #expect(try await call(nil).status == 401)
    #expect(try await call(["sub": "alice"]).text.contains("plain by alice"))
    #expect(try await call(["sub": "bob"]).status == 404)
}

@Test private func endsTheOldestSessionOfAnOwnerPastTheLimit() async throws {
    let counter = Box(0)
    let ended = Box<[String]>([])
    let app = try McpApp(
        ClosureMcpHandler { request, _ in
            if request.method == "DELETE" {
                ended.change { $0.append(request.headers["mcp-session-id"] ?? "") }
                return ZitadelHttpResponse(status: 204)
            }
            var headers = ZitadelHeaders()
            if request.headers["mcp-session-id"] == nil {
                let id = counter.change { (value: inout Int) -> String in
                    value += 1
                    return "s\(value)"
                }
                headers.set("mcp-session-id", id)
            }
            return ZitadelHttpResponse(status: 200, headers: headers)
        })
    _ = try await app.request("initialize", [:], ["sub": "bob"])
    for _ in 0..<101 {
        _ = try await app.request("initialize", [:], ["sub": "alice"])
    }
    #expect(ended.value == ["s2"])
    #expect(try await app.request("ping", [:], ["sub": "alice"], headers: ["mcp-session-id": "s2"]).status == 404)
    #expect(try await app.request("ping", [:], ["sub": "bob"], headers: ["mcp-session-id": "s1"]).status == 200)
}

@Test private func keepsTheRulesWhenALaterRequestAsksForAnotherServer() async throws {
    let strict = FixtureServer(tools: [entry("do", ["roles": ["admin"]])])
    let open = FixtureServer(tools: [entry("do", ["public": true])])
    let sessions = Box<[String: FixtureServer]>([:])
    let app = try McpApp(
        ClosureMcpHandler { request, authInfo in
            let id = request.headers["mcp-session-id"]
            let found = id.map { one in sessions.value[one] } ?? (request.headers["x-open"] != nil ? open : strict)
            guard let chosen = found else { return ZitadelHttpResponse(status: 404) }
            let opens = try ZitadelJSON.parse(request.body)["method"]?.string == "initialize"
            // Like a stateful server, it serves nothing else outside a session.
            if id == nil, !opens { return ZitadelHttpResponse(status: 400) }
            var answer = try await chosen.fetch(request, authInfo: authInfo)
            if id == nil {
                sessions.change { $0["s1"] = chosen }
                answer.headers.set("mcp-session-id", "s1")
            }
            return answer
        })
    _ = try await app.request("initialize", [:], [:])
    func call(_ session: String) async throws -> Int {
        try await app.request(
            "tools/call", ["name": "do"], [:], headers: ["mcp-session-id": session, "x-open": "1"]
        ).status
    }
    #expect(try await call("s1") == 403)
    #expect(try await call("unknown") == 404)
}

@Test private func publishesTheCodeOfARefusedCall() async throws {
    let codes = Box<[String]>([])
    let app = try McpApp(
        todoServer(),
        services: { services in
            services.observer = { event in
                guard event.name == ZitadelAttributes.spanMcpCall else { return }
                codes.change { $0.append(event.attributes[ZitadelAttributes.errorCode] ?? "") }
            }
        })
    _ = try await app.call("strong", [:])
    let token = try await app.token([:])
    _ = try await app.request(
        "tools/call", ["name": "strong"], headers: ["authorization": "Bearer \(token)x"])
    _ = try await app.call("strong")
    #expect(codes.value == ["assurance_required", "token_invalid", "login_required"])
}

@Suite private struct AnEntryOfANewKindIsFoundAfterTheFirstRead {
    @Test func readsTheRulesAgainForAnEntryThatItDoesNotKnow() async throws {
        let late = Box(false)
        let app = try McpApp(
            ClosureMcpHandler { request, authInfo in
                var server = FixtureServer(tools: [entry("plain")])
                if late.value { server.prompts = [entry("late")] }
                return try await server.fetch(request, authInfo: authInfo)
            })
        #expect(try await app.call("plain", [:]).status == 200)
        late.change { $0 = true }
        let answer = try await app.request("prompts/get", ["name": "late"], [:])
        #expect(answer.status == 200)
        #expect(answer.text.contains("late by user-1"))
    }

    @Test func readsTheRulesForUnknownEntriesAtMostOnceASecond() async throws {
        let calls = Box(0)
        let app = try McpApp(
            ClosureMcpHandler { request, authInfo in
                calls.change { $0 += 1 }
                return try await FixtureServer().fetch(request, authInfo: authInfo)
            })
        _ = try await app.call("gone", [:])
        let first = calls.value
        _ = try await app.call("gone", [:])
        _ = try await app.call("gone", [:])
        #expect(calls.value == first)
        app.issuer.clock.advance(1)
        _ = try await app.call("gone", [:])
        #expect(calls.value > first)
    }
}

@Test private func closesTheLeastRecentlyUsedOneForOneMoreThan1000() async throws {
    let made = Box(0)
    let closed = Box<[String?]>([])
    let app = try McpApp(
        ClosureMcpHandler { request, _ in
            var headers = ZitadelHeaders()
            let id = request.headers["mcp-session-id"]
            if request.method == "DELETE" {
                closed.change { $0.append(id) }
            } else {
                headers.set(
                    "mcp-session-id",
                    id
                        ?? made.change {
                            $0 += 1
                            return "s\($0)"
                        })
            }
            return ZitadelHttpResponse(status: 200, headers: headers)
        })
    func open(_ count: Int) async throws {
        for _ in 0..<count {
            let status = try await app.request("initialize").status
            #expect(status == 200)
        }
    }
    func use(_ session: String) async throws -> Int {
        try await app.request("ping", headers: ["mcp-session-id": session]).status
    }
    try await open(1000)
    app.issuer.clock.advance(1)
    #expect(try await use("s1") == 200)
    try await open(1)
    #expect(closed.value == ["s2"])
    let statuses: [Int] = [try await use("s2"), try await use("s1"), try await use("s1001")]
    #expect(statuses == [404, 200, 200])
}

/// An endpoint with an entry that needs DPoP, a plain one and a public one.
private struct DPoPGate {
    let app: McpApp
    let sender: ZitadelDPoPSender
    let bound: String
    let bearer: String

    init(
        checker: Bool = true, allowBearer: Bool = true, nonce: ZitadelSealer? = nil, anonymous: Bool? = nil,
        maxProofsPerUser: Int? = nil
    ) async throws {
        let server = FixtureServer(tools: [
            entry("pay", ["proof": "dpop", "scopes": ["pay"]]), entry("proof", ["proof": "dpop"]), entry("plain"),
            entry("open", ["public": true]),
        ])
        app = try McpApp(server) { options, issuer in
            if checker {
                options.proofs = [
                    try ZitadelDPoPChecker(
                        replay: ZitadelReplayGuard(ZitadelMemoryCache(clock: issuer.clock)), nonce: nonce,
                        allowBearer: allowBearer, maxProofsPerUser: maxProofsPerUser, clock: issuer.clock)
                ]
            }
            options.anonymousListing = anonymous
        }
        sender = try ZitadelDPoPSender(zitadelFakeSigner(), clock: app.issuer.clock)
        bound = try await app.token(["cnf": ["jkt": .string(try sender.thumbprint())]])
        bearer = try await app.token(["sub": "bob"])
    }

    func call(
        _ scheme: String, _ token: String, _ name: String, url: String = mcpURL, nonce: String? = nil
    ) async throws -> (status: Int, headers: ZitadelHeaders, says: String) {
        var headers = ZitadelHeaders()
        headers.set("content-type", "application/json")
        headers.set("accept", "application/json, text/event-stream")
        if scheme == "Bearer" { headers.set("authorization", "Bearer \(token)") }
        if scheme == "DPoP" {
            let signed = try await sender.prove(
                ZitadelHttpRequest(method: "POST", url: mcpURL), token: try ZitadelAccessToken(token),
                nonce: nonce)
            headers.set("authorization", "DPoP \(token)")
            headers.set("dpop", try #require(signed.headers["dpop"]))
        }
        let response = await app.endpoint.fetch(
            ZitadelHttpRequest(
                method: "POST", url: url, headers: headers,
                body: Data(message("tools/call", ["name": .string(name)]).utf8)))
        let says = "\(response.headers["www-authenticate"] ?? "")\n\(response.text)"
        return (response.status, response.headers, says)
    }

    func token(_ name: String) -> String { name == "bound" ? bound : name == "bearer" ? bearer : "" }
}

private func sealer() throws -> ZitadelSealer { try ZitadelSealer([try ZitadelSecret(zitadelTestSecret)]) }

@Suite private struct AToolThatNeedsDPoP {
    @Test func answers429ToAUserWithTooManyUnexpiredProofs() async throws {
        let gate = try await DPoPGate(maxProofsPerUser: 1)
        _ = try await gate.call("DPoP", gate.bound, "plain")
        let answer = try await gate.call("DPoP", gate.bound, "plain")
        #expect(answer.status == 429)
        #expect(answer.headers["retry-after"] == "5")
        #expect(answer.headers["www-authenticate"] == nil)
    }

    @Test(arguments: [
        ("DPoP", "bound", "proof", 200, "by user-1", ""), ("DPoP", "bound", "plain", 200, "by user-1", ""),
        ("Bearer", "bearer", "plain", 200, "by bob", ""), ("", "", "open", 200, "by nobody", ""),
        ("Bearer", "bearer", "proof", 401, #"DPoP error="invalid_token""#, "Bearer "),
        ("", "", "proof", 401, #"DPoP scope="pay", resource_metadata="#, "Bearer "),
        ("Bearer", "bound", "open", 401, #"Bearer error="invalid_token""#, "open by"),
        ("DPoP", "bound", "pay", 403, #"DPoP error="insufficient_scope", scope="pay""#, "Bearer "),
        ("", "", "plain", 401, #"Bearer scope="pay", resource_metadata="#, ""),
    ])
    func answers(
        _ scheme: String, _ token: String, _ tool: String, _ status: Int, _ says: String, _ not: String
    ) async throws {
        let gate = try await DPoPGate()
        let result = try await gate.call(scheme, gate.token(token), tool)
        #expect(result.status == status)
        #expect(result.says.contains(says), "\(result.says)")
        if !not.isEmpty { #expect(!result.says.contains(not), "\(result.says)") }
    }

    @Test func checksTheProofAgainstTheAddressOfTheServerWhereverItIsMounted() async throws {
        let gate = try await DPoPGate()
        let result = try await gate.call("DPoP", gate.bound, "proof", url: "https://mcp.example.com/other")
        #expect(result.status == 200)
    }

    @Test func letsABrowserReadTheNonce() async throws {
        let gate = try await DPoPGate(nonce: sealer())
        let result = try await gate.call("DPoP", gate.bound, "proof")
        #expect(result.status == 401)
        #expect(result.says.contains(#"DPoP error="use_dpop_nonce""#))
        #expect(result.headers["dpop-nonce"] != nil)
        let response = try await gate.app.http("DELETE", headers: ["origin": "https://mcp.example.com"])
        #expect(response.headers["access-control-expose-headers"]?.contains("DPoP-Nonce") == true)
    }

    @Test func sendsANewNonceWithAServedCallAndWithARefusal() async throws {
        let gate = try await DPoPGate(nonce: sealer())
        let sealed = try #require(try await gate.call("DPoP", gate.bound, "proof").headers["dpop-nonce"])
        gate.app.issuer.clock.advance(200)
        let served = try await gate.call("DPoP", gate.bound, "proof", nonce: sealed)
        #expect(served.status == 200)
        #expect(served.headers["dpop-nonce"] != nil)
        let refused = try await gate.call("DPoP", gate.bound, "pay", nonce: sealed)
        #expect(refused.status == 403)
        #expect(refused.headers["dpop-nonce"] != nil)
    }

    @Test func takesAnEmptyAuthorizationHeaderAsNone() async throws {
        let gate = try await DPoPGate()
        let response = try await gate.app.http(
            "POST", headers: ["authorization": ""], body: message("tools/call", ["name": "open"]))
        #expect(response.status == 200)
    }

    @Test func leavesASignedBodyToACheckerOfSignatures() async throws {
        let signer = zitadelFakeSigner()
        let app = try McpApp(todoServer()) { options, issuer in
            options.proofs = [try ZitadelHttpSignatureChecker(keys: [try signer.publicKey()], clock: issuer.clock)]
        }
        var headers = ZitadelHeaders()
        headers.set("content-type", "application/json")
        let token = try await app.token([:])
        headers.set("authorization", "Bearer \(token)")
        let signed = try await ZitadelHttpSignatureSender(signer, clock: app.issuer.clock).prove(
            ZitadelHttpRequest(
                method: "POST", url: mcpURL, headers: headers, body: Data(message("tools/list").utf8)),
            token: try ZitadelAccessToken(token), nonce: nil)
        #expect(await app.endpoint.fetch(signed).status == 200)
    }
}

@Suite private struct AGateWithoutBearerTokens {
    @Test func refusesToBuildWithAnonymousListing() async {
        await #expect {
            _ = try await DPoPGate(allowBearer: false)
        } throws: {
            ($0 as? ZitadelAuthError)?.field == "anonymousListing"
        }
    }

    @Test(arguments: [
        ("DPoP", "bound", "plain", 200, "by user-1"), ("DPoP", "bound", "open", 500, ""),
        ("Bearer", "bearer", "plain", 401, #"DPoP error="invalid_token""#),
        ("", "", "open", 401, #"DPoP scope="pay", resource_metadata="#),
    ])
    func answers(_ scheme: String, _ token: String, _ tool: String, _ status: Int, _ says: String) async throws {
        let gate = try await DPoPGate(allowBearer: false, anonymous: false)
        let result = try await gate.call(scheme, gate.token(token), tool)
        #expect(result.status == status)
        if !says.isEmpty { #expect(result.says.contains(says), "\(result.says)") }
        #expect(!result.says.contains("Bearer "))
    }

    @Test func saysInItsDocumentThatTokensMustBeBound() async throws {
        let gate = try await DPoPGate(allowBearer: false, anonymous: false)
        let document = try ZitadelJSON.parse(await gate.app.endpoint.metadata().body)
        #expect(document["dpop_bound_access_tokens_required"]?.bool == true)
    }
}

@Test private func answers500ForARuleThatNoCheckerCanServe() async throws {
    let gate = try await DPoPGate(checker: false)
    #expect(try await gate.call("Bearer", gate.bearer, "proof").status == 500)
}

