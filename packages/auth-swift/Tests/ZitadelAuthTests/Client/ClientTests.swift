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
