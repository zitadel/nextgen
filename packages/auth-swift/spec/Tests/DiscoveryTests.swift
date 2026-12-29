import Foundation
import Testing
import ZitadelAuth

@Test("finds the endpoints of the server") private func FindsTheEndpointsOfTheServer() async throws {
    let app = try await App.start()
    #expect(try await app.auth.metadata().tokenEndpoint == "\(app.server)/zitadel/token")
}

@Test("reads the document once") private func ReadsTheDocumentOnce() async throws {
    let faults = Faults()
    let app = try await App.start(options: through(faults))
    _ = try await app.auth.metadata()
    _ = try await app.auth.metadata()
    #expect(faults.state.value.discoveries == 1)
}

@Test("reads the document again after an outage") private func ReadsTheDocumentAgainAfterAnOutage() async throws {
    let faults = Faults()
    faults.state.change { $0.down = true }
    let app = try await App.start(options: through(faults))
    #expect(await errorCode { _ = try await app.auth.metadata() } == .serverUnavailable)
    faults.state.change { $0.down = false }
    #expect(try await app.auth.metadata().tokenEndpoint == "\(app.server)/zitadel/token")
}

@Test("fails early for an address without a server") private func FailsEarlyForAnAddressWithoutAServer() async throws {
    let auth = try ZitadelAuth(
        ZitadelAuthConfig(issuer: ZitadelIssuer("http://127.0.0.1:1"), clientId: ZitadelClientId("test-client")))
    #expect(await errorCode { try await auth.ready() } == .serverUnavailable)
}
