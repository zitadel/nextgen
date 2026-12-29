import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

@Test private func FixedRegistration() async throws {
    let issuer = "https://issuer.example.com"
    let server = try ZitadelServerMetadata.parse(
        ["issuer": .string(issuer), "token_endpoint": .string("\(issuer)/token")], issuer: issuer)
    try await passes(
        zitadelRegistrationContract(
            { try ZitadelFixedRegistration(issuer: ZitadelIssuer(issuer), clientId: ZitadelClientId("c")) },
            server: server))
}
