import Foundation
import Testing
import ZitadelAuth

@Test private func TheServerIsDiscovered() async throws {
    let app = try await App.start()
    #expect(try await app.auth.metadata().tokenEndpoint == "\(app.server)/zitadel/token")
}

@Test private func TheServerIsReadAgainAfterAnOutage() async throws {
    let faults = Faults()
    faults.state.change { $0.down = true }
    let app = try await App.start(options: through(faults))
    #expect(await errorCode { _ = try await app.auth.metadata() } == .serverUnavailable)
    faults.state.change { $0.down = false }
    #expect(try await app.auth.metadata().tokenEndpoint == "\(app.server)/zitadel/token")
}

@Test private func AServerThatDoesNotAnswerIsNotReady() async throws {
    let auth = try ZitadelAuth(
        ZitadelAuthConfig(issuer: ZitadelIssuer("http://127.0.0.1:1"), clientId: ZitadelClientId("test-client")))
    #expect(await errorCode { try await auth.ready() } == .serverUnavailable)
}
