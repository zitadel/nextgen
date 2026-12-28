import Foundation
import Testing
import ZitadelAuth

@Test private func AJobGetsATokenWithoutAUser() async throws {
    let app = try await App.start()
    let token = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token()
    #expect(!token.reveal().isEmpty)
    try await app.auth.tokens.revoke(token)
}

@Test private func AJobWithARefusedCredentialGetsNoToken() async throws {
    let faults = Faults()
    faults.state.change { $0.refuse = true }
    let app = try await App.start(options: through(faults))
    let source = app.auth.tokens.service(resource: try ZitadelResourceUrl(api))
    let code = await errorCode { _ = try await source.token() }
    #expect(code == .serverRefused || code == .renewalRefused)
}
