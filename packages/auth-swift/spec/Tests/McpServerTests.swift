import Foundation
import MCP
import Testing
import ZitadelAuth
import ZitadelAuthMCP

/// An MCP server with one tool behind the endpoint of the application.
func serve(_ app: App) throws -> ZitadelResourceUrl {
    let handler = ZitadelMcpSDKHandler { _ in
        let server = Server(name: "orders", version: "1", capabilities: .init(tools: .init()))
        await server.setHandler(for: ListTools.self) { _, _ in
            .init(tools: [Tool(name: "list", description: "Lists the orders.", inputSchema: ["type": "object"])])
        }
        await server.setHandler(for: CallTool.self) { _, _ in
            .init(content: [.text("none", annotations: nil, meta: nil)])
        }
        return server
    }
    let address = try ZitadelResourceUrl("\(app.url)/mcp")
    let endpoint = try ZitadelMcpEndpoint(
        app.auth, handler,
        ZitadelMcpEndpointOptions(
            resourceURL: address, audiences: [ZitadelAudience(api)], callers: [.user, .service]))
    app.page("/mcp", raw { await endpoint.fetch($0) })
    app.page("/.well-known/", raw { await endpoint.fetch($0) })
    return address
}

/// The answer of the tool to a client of the official SDK.
func call(_ address: ZitadelResourceUrl, _ http: any ZitadelHttpClient) async throws -> String {
    let client = Client(name: "agent", version: "1")
    try await client.connect(transport: ZitadelMcpTransport(address, client: http))
    let content = try await client.callTool(name: "list").content
    await client.disconnect()
    guard case .text(let text, _, _) = content.first else { return "" }
    return text
}

@Test private func AnMCPServerAnswersACallWithAToken() async throws {
    let app = try await App.start()
    let address = try serve(app)
    let token = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token().reveal()
    let http = ZitadelClosureHttpClient { request in
        var sent = request
        sent.headers.set("authorization", "Bearer \(token)")
        return try await ZitadelURLSessionClient().send(sent)
    }
    #expect(try await call(address, http) == "none")
}

@Test("refuses a call without a token and names its login server") private func RefusesACallWithoutATokenAndNamesItsLoginServer() async throws {
    let app = try await App.start()
    _ = try serve(app)
    let answer = try await app.send(
        "/mcp", method: "POST",
        headers: [("content-type", "application/json"), ("accept", "application/json, text/event-stream")],
        body: #"{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list"}}"#)
    #expect(answer.status == 401)
    #expect(answer.headers["www-authenticate"]?.contains("resource_metadata=") == true)
}

@Test private func AnMCPServerRefusesACallWithoutAToken() async throws {
    let address = try serve(try await App.start())
    await #expect(throws: (any Error).self) { _ = try await call(address, ZitadelURLSessionClient()) }
}

@Test("refuses a token that is not one") private func RefusesATokenThatIsNotOne() async throws {
    let app = try await App.start()
    _ = try serve(app)
    let answer = try await app.send(
        "/mcp", method: "POST",
        headers: [
            ("content-type", "application/json"), ("accept", "application/json, text/event-stream"),
            ("authorization", "Bearer nonsense"),
        ],
        body: #"{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list"}}"#)
    #expect(answer.status == 401)
}
