import Foundation
import Testing
import ZitadelAuth
import ZitadelAuthTestKit

private func source(_ app: App) throws -> any ZitadelTokenSource {
    let credential = try ZitadelSignedCredential(zitadelFakeSigner(), clientId: ZitadelClientId("test-client"))
    return app.auth.tokens.service(resource: try ZitadelResourceUrl(api), credential: credential)
}

@Test private func AJobProvesItselfWithASignedToken() async throws {
    let app = try await App.start()
    #expect(try await !source(app).token().reveal().isEmpty)
}

@Test private func ASignedProofThatTheServerRefusesGivesNoToken() async throws {
    let faults = Faults()
    faults.state.change { $0.refuse = true }
    let app = try await App.start(options: through(faults))
    let token = try source(app)
    let code = await errorCode { _ = try await token.token() }
    #expect(code == .serverRefused || code == .renewalRefused)
}
