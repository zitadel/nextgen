import Foundation
import Testing
import ZitadelAuth
import ZitadelAuthTestKit

private func source(_ app: App) throws -> any ZitadelTokenSource {
    let credential = try ZitadelSignedCredential(zitadelFakeSigner(), clientId: ZitadelClientId("test-client"))
    return app.auth.tokens.service(resource: try ZitadelResourceUrl(api), credential: credential)
}

@Test("gets a token without a client secret") private func GetsATokenWithoutAClientSecret() async throws {
    let app = try await App.start()
    #expect(try await !source(app).token().reveal().isEmpty)
}

@Test("passes on the refusal of the server") private func PassesOnTheRefusalOfTheServer() async throws {
    let faults = Faults(code: "invalid_client")
    faults.state.change { $0.refuse = true }
    let app = try await App.start(options: through(faults))
    let token = try source(app)
    let thrown = await #expect(throws: ZitadelAuthError.self) { _ = try await token.token() }
    #expect(thrown?.serverError == "invalid_client")
    #expect(thrown?.code == .serverRefused || thrown?.code == .renewalRefused)
}
