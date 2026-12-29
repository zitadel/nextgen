import Foundation
import Testing
import ZitadelAuth
import ZitadelAuthMCP

private let owner = "ada"

private func client(_ app: App, _ server: ZitadelResourceUrl) throws -> ZitadelMcpClient {
    let origin = String(server.value.dropLast("/mcp".count))
    return try ZitadelMcpClient(app.auth, ZitadelMcpClientOptions(appClientServers: [origin]))
}

private func agent(privateHosts: [String]) async throws -> App {
    try await App.start(
        options: ZitadelAuthOptions(
            services: ZitadelServices(http: ZitadelPinnedHttpClient()), allowedPrivateHosts: privateHosts))
}

@Test("logs in and reaches a protected server") private func LogsInAndReachesAProtectedServer() async throws {
    let app = try await agent(privateHosts: ["127.0.0.1"])
    let server = try serve(app)
    let mcp = try client(app, server)
    let error = await #expect(throws: ZitadelAuthError.self) {
        _ = try await mcp.connect(server, owner: owner)
    }
    let location = try await app.send(error?.loginURL ?? "").location ?? ""
    #expect(URL(string: location)?.path == "/auth/callback")
    let finished = try await mcp.finish(ZitadelHttpRequest(url: location), owner: owner)
    #expect(finished == server)
    let http = try await mcp.connect(server, owner: owner)
    #expect(try await call(server, http) == "none")
}

@Test("refuses a server with a private address") private func RefusesAServerWithAPrivateAddress() async throws {
    let app = try await agent(privateHosts: [])
    let server = try serve(app)
    let mcp = try client(app, server)
    let error = await #expect(throws: ZitadelAuthError.self) {
        _ = try await mcp.connect(server, owner: owner)
    }
    #expect(error?.loginURL == nil)
}

@Test("refuses one that is not allowed") private func RefusesOneThatIsNotAllowed() async throws {
    let app = try await agent(privateHosts: ["127.0.0.1"])
    let server = try serve(app)
    let origin = String(server.value.dropLast("/mcp".count))
    let issuers = [try ZitadelIssuer("https://other.example.com")]
    let mcp = try ZitadelMcpClient(app.auth, ZitadelMcpClientOptions(allowedIssuers: issuers, appClientServers: [origin]))
    #expect(await errorCode { _ = try await mcp.connect(server, owner: owner) } == .issuerNotAllowed)
}
