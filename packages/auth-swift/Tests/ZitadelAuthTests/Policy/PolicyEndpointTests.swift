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

@Test private func MCPVectors() async throws {
    let file = try vectors("mcp")
    var server = FixtureServer()
    server.tools = entries(file["rules"])
    for (index, rule) in try list(file["malformedRules"]).enumerated() {
        server.tools.append(.init(name: "malformed\(index)", meta: broken(rule)))
    }
    server.resources = entries(file["resources"])
    server.prompts = entries(file["prompts"])
    for (uri, rule) in file["resourceTemplates"]?.object ?? ZitadelJSONObject() {
        server.templates.append(.init(name: uri, meta: rule.object?.keys.isEmpty == true ? nil : access(rule)))
    }
    let gate = try McpGate(server, callers: try #require(file["callers"]))
    try await each("mcp", "cases") { one in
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
    try await each("mcp", "malformedRules") { _ in
        var params = ZitadelJSONObject([("name", .string("malformed\(index)"))])
        params["arguments"] = .object(ZitadelJSONObject())
        let status = try await gate.call("boss", "tools/call", params).status
        #expect(status == 500)
        index += 1
    }
}

private func shared() throws -> ZitadelJSON { try vectors("mcp_gate") }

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

private func named(_ name: String) -> ZitadelJSONObject { ZitadelJSONObject([("name", .string(name))]) }

private func names(_ response: ZitadelHttpResponse) throws -> [String] {
    let raw = response.text
    let line = raw.split(separator: "\n").first { $0.hasPrefix("data:") }
    let answer = try ZitadelJSON.parse(line.map { String($0.dropFirst(5)) } ?? raw)
    return (answer["result"]?["tools"]?.array ?? []).map { $0["name"]!.string! }.sorted()
}

@Test private func SharedVisibilityVectors() async throws {
    let file = try shared()
    let visibility = try #require(file["visibility"])
    let server = FixtureServer(tools: entries(visibility["entries"]))
    try await each("mcp_gate", "visibility.lists") { one in
        let built = try gate(server, file) { $0.visibleToEveryone = one["visibleToEveryone"]!.bool! }
        let listed = try names(try await built.call(one["caller"]?.string, "tools/list"))
        #expect(listed == one["names"]!.strings!.sorted(), "\(one.text())")
    }
    let built = try gate(server, file) { $0.visibleToEveryone = true }
    try await each("mcp_gate", "visibility.calls") { one in
        let status = try await built.call(one["caller"]?.string, "tools/call", named(one["tool"]!.string!)).status
        #expect(status == one["status"]?.int, "\(one.text())")
    }
}

@Test private func SharedMalformedVisibilityIsRefused() async throws {
    let file = try shared()
    try await each("mcp_gate", "visibility.malformed") { one in
        let built = try gate(FixtureServer(tools: [.init(name: "broken", meta: broken(one))]), file)
        #expect(try await built.call("ada", "tools/call", named("broken")).status == 500, "\(one.text())")
    }
}

private struct Allow: ZitadelCoazEvaluator {
    func evaluate(_ questions: [ZitadelEvaluation]) async throws -> [ZitadelAnswer] {
        questions.map { _ in ZitadelAnswer(allowed: true) }
    }
}

@Test private func SharedPolicyVisibilityVectors() async throws {
    let file = try shared()
    let policy = try #require(file["policy"])
    var server = FixtureServer()
    for (name, entry) in try #require(policy["entries"]?.object) {
        var meta = ZitadelJSONObject()
        if let rule = entry["rule"] { meta["com.zitadel/access"] = rule }
        if entry["mapped"]?.bool == true {
            for (key, value) in try ZitadelPolicyMeta.coaz("use", "entry", name) { meta[key] = value }
        }
        server.tools.append(.init(name: name, meta: .object(meta)))
    }
    try await each("mcp_gate", "policy.anonymousLists") { one in
        let built = try gate(server, file) {
            $0.decider = Allow()
            $0.visibleToEveryone = one["visibleToEveryone"]!.bool!
        }
        let listed = try names(try await built.call(nil, "tools/list"))
        #expect(listed == one["names"]!.strings!.sorted(), "\(one.text())")
        try await each("mcp_gate", "policy.anonymousCalls") { call in
            let status = try await built.call(nil, "tools/call", named(call["name"]!.string!)).status
            #expect(status == call["status"]?.int, "\(call.text())")
        }
    }
}

@Test private func SharedSessionVectors() async throws {
    let file = try shared()
    let server = FixtureServer(tools: entries(file["visibility"]?["entries"]), sessionId: "s1")
    try await each("mcp_gate", "sessions") { session in
        let built = try gate(server, file)
        _ = try await built.call(session["opener"]?.string, "tools/list")
        for one in try list(session["requests"]) {
            let method = one["method"]!.string!
            let status = try await built.call(
                one["caller"]?.string, method, method == "tools/call" ? named("plain") : ZitadelJSONObject(),
                headers: ["mcp-session-id": "s1"]
            ).status
            #expect(status == one["status"]?.int, "\(session["name"]!.text()) \(one.text())")
        }
    }
}

@Test private func SharedURIVectors() async throws {
    let file = try shared()
    let uris = try #require(file["uris"])
    var server = FixtureServer(resources: entries(uris["resources"]))
    server.templates = try list(uris["templates"]).map { .init(name: $0.string!) }
    let built = try gate(server, file)
    try await each("mcp_gate", "uris.cases") { one in
        let status = try await built.call(
            one["caller"]?.string, "resources/read", ZitadelJSONObject([("uri", one["uri"]!)])
        ).status
        #expect(status == one["status"]?.int, "URI \(one.text())")
    }
}

@Test private func SharedNoAnonymousListingVectors() async throws {
    let file = try shared()
    let one = try #require(file["noAnonymousListing"])
    let server = FixtureServer(tools: entries(file["visibility"]?["entries"]))
    for decider in [nil, Allow()] as [(any ZitadelCoazEvaluator)?] {
        let built = try gate(server, file) {
            $0.anonymousListing = false
            $0.decider = decider
        }
        #expect(try await built.call(nil, one["method"]!.string!).status == one["status"]?.int)
    }
}

@Test private func SharedAddressVectors() async throws {
    let file = try shared()
    let server = FixtureServer(tools: entries(file["visibility"]?["entries"]))
    try await each("mcp_gate", "addresses") { one in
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
        #expect(answer.status == one["status"]?.int, "\(one.text())")
    }
}

@Test private func SharedStreamVectors() async throws {
    let file = try shared()
    let server = FixtureServer(tools: entries(file["visibility"]?["entries"]), sessionId: "s1")
    try await each("mcp_gate", "streams") { one in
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
        #expect(status == one["status"]?.int, "\(one.text())")
    }
}

private final class Warnings: @unchecked Sendable {
    private let lock = NSLock()
    private var found: [String] = []
    var fields: [String] { lock.withLock { found } }
    func add(_ event: ZitadelEvent) {
        guard event.name == "warn" else { return }
        lock.withLock { found.append(event.attributes["field"] ?? "") }
    }
}

@Test private func AMappingNeedsAPolicyEngine() async throws {
    let warnings = Warnings()
    let issuer = ZitadelFakeIssuer()
    let services = ZitadelServices(http: issuer, clock: issuer.clock, observer: { warnings.add($0) })
    let auth = try ZitadelAuth(issuer.config(), options: ZitadelAuthOptions(services: services))
    var options = ZitadelMcpEndpointOptions(resourceURL: try ZitadelResourceUrl(mcpURL))
    options.audiences = [try ZitadelAudience(issuer.clientId)]
    let mapped = FixtureServer.Entry(
        name: "mapped", meta: .object(try ZitadelPolicyMeta.coaz("read", "list", "1")))
    let endpoint = try ZitadelMcpEndpoint(auth, FixtureServer(tools: [mapped]), options)
    #expect(warnings.fields == ["audiences"])
    _ = endpoint.mayCall(mapped.meta!, nil, .tools)
    #expect(warnings.fields == ["audiences", "decider"])
}
