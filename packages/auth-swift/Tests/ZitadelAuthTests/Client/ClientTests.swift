import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

@Test private func AppClientServerVectors() async throws {
    let issuer = ZitadelFakeIssuer()
    let auth = try ZitadelAuth(issuer.config(), options: ZitadelAuthOptions(services: issuer.services))
    try await each("app_client", "cases") { one in
        let listed = one["listed"]!.strings!
        let client = try ZitadelMcpClient(auth, ZitadelMcpClientOptions(appClientServers: listed))
        #expect(client.usesAppClient(one["server"]!.string!) == one["used"]?.bool, "\(one["name"]!.text())")
    }
    try await each("app_client", "refused") { one in
        #expect(throws: ZitadelAuthError.self, "\(one.text())") {
            _ = try ZitadelMcpClient(auth, ZitadelMcpClientOptions(appClientServers: [one.string!]))
        }
    }
}

private final class Warned: @unchecked Sendable {
    private let lock = NSLock()
    private var found: [String] = []
    var fields: [String] { lock.withLock { found } }
    func add(_ event: ZitadelEvent) {
        guard event.name == "warn" else { return }
        lock.withLock { found.append(event.attributes["field"] ?? "") }
    }
}

@Test private func OnlyPublicAddressesAreDialed() async throws {
    let issuer = ZitadelFakeIssuer()
    let warned = Warned()
    let services = ZitadelServices(observer: { warned.add($0) })
    let auth = try ZitadelAuth(issuer.config(), options: ZitadelAuthOptions(services: services))
    let client = try ZitadelMcpClient(auth)
    // Without a store the tokens are lost on a restart.
    #expect(warned.fields == ["store"])
    // The default client cannot pin an address, and the error names what to replace.
    do {
        _ = try await client.connect(try ZitadelResourceUrl("https://93.184.216.34/mcp"), owner: "user")
        Issue.record("connected")
    } catch let error as ZitadelAuthError {
        #expect(error.field == "http")
    }
}

private struct OwnStore: ZitadelTokenStore {
    func get(_ key: String) async throws -> String? { nil }
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws {}
    func take(_ key: String) async throws -> String? { nil }
}

@Test private func ATokenStoreNeedsSecrets() throws {
    let issuer = ZitadelFakeIssuer()
    var config = try issuer.config()
    config.secrets = nil
    config.redirectURL = nil
    config.lifetime = nil
    let redirect = "https://app.example.com/callback"
    let auth = try ZitadelAuth(config, options: ZitadelAuthOptions(services: issuer.services))
    do {
        _ = try ZitadelMcpClient(auth, ZitadelMcpClientOptions(store: OwnStore(), redirectURL: redirect))
        Issue.record("accepted")
    } catch let error as ZitadelAuthError {
        #expect(error.field == "secrets")
    }
    _ = try ZitadelMcpClient(
        auth, ZitadelMcpClientOptions(store: ZitadelMemoryTokenStore(), redirectURL: redirect))
}
