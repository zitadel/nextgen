import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

/// A small MCP server, as the vectors describe their servers.
struct FixtureServer: ZitadelMcpHandler {
    struct Entry: Sendable {
        var name: String
        var meta: ZitadelJSON?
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
                if key == "name" { out["inputSchema"] = ["type": "object"] }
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
            result = ["content": [["type": "text", "text": .string(name)]]]
        }
        var answer = ZitadelJSONObject([("jsonrpc", "2.0")])
        answer["id"] = message?["id"] ?? .null
        answer["result"] = result
        return ZitadelHttpResponse(
            status: 200, headers: head, body: Data(ZitadelJSON.object(answer).text().utf8))
    }
}

let mcpURL = "https://mcp.example.com/mcp"

struct Gate {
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
