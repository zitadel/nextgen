import Foundation
import Testing
import ZitadelAuth

private func asked(_ app: App) throws -> ZitadelProtectedResource {
    try app.auth.resource(
        ZitadelResourceUrl(api),
        verifier: ZitadelRemoteVerifier(app.auth.tokenClient, services: app.auth.services))
}

@Test private func AnAPIAsksTheServerAboutAToken() async throws {
    let app = try await App.start()
    let resource = try asked(app)
    let token = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token().reveal()
    // The mock answers introspection without the claims of the login, so its user
    // counts as a service there.
    #expect(await refused(resource, token) == .permissionMissing)
    #expect(await refused(resource, "not-a-token") == .tokenInvalid)
}

@Test private func AnAPICannotAskAServerThatIsDown() async throws {
    let faults = Faults()
    let app = try await App.start(options: through(faults))
    let resource = try asked(app)
    let token = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token().reveal()
    faults.state.change { $0.down = true }
    #expect(await refused(resource, token) == .serverUnavailable)
}

@Test private func AnActiveTokenForAnotherAPIIsRefused() async throws {
    let app = try await App.start()
    let resource = try asked(app)
    let other = try await app.auth.tokens.service(resource: ZitadelResourceUrl("https://other.example.com"))
        .token().reveal()
    #expect(await refused(resource, other) == .tokenInvalid)
}
