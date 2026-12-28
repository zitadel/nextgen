import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

@Test func AppClientServerVectors() async throws {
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

@Test func OnlyPublicAddressesAreDialed() async throws {
    let issuer = ZitadelFakeIssuer()
    let auth = try ZitadelAuth(issuer.config())
    let client = try ZitadelMcpClient(auth)
    // The default client cannot pin an address, and the error names what to replace.
    do {
        _ = try await client.connect(try ZitadelResourceUrl("https://93.184.216.34/mcp"), owner: "user")
        Issue.record("connected")
    } catch let error as ZitadelAuthError {
        #expect(error.field == "http")
    }
}
