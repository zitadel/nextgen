import Foundation
import Testing
import ZitadelAuth

private func asked(_ app: App) throws -> ZitadelProtectedResource {
    try app.auth.resource(
        ZitadelResourceUrl(api),
        verifier: ZitadelRemoteVerifier(app.auth.tokenClient, services: app.auth.services))
}

@Test("refuses a token the server does not know") private func RefusesATokenTheServerDoesNotKnow() async throws {
    let app = try await App.start()
    let resource = try asked(app)
    #expect(await refused(resource, "not-a-token") == .tokenInvalid)
}

@Test("accepts a token that the server calls active") private func AcceptsATokenThatTheServerCallsActive() async throws {
    let app = try await App.start()
    let resource = try app.auth.resource(
        ZitadelResourceUrl(api),
        options: ZitadelProtectedResourceOptions(callers: [.user, .service]),
        verifier: ZitadelRemoteVerifier(app.auth.tokenClient, services: app.auth.services))
    let token = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token().reveal()
    #expect(await refused(resource, token) == nil)
}

@Test private func AnAPIAsksTheServerAboutAToken() async throws {
    let app = try await App.start()
    let resource = try asked(app)
    let token = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token().reveal()
    #expect(await refused(resource, token) == .permissionMissing)
}

@Test("answers 503 when the server cannot be asked") private func Answers503WhenTheServerCannotBeAsked() async throws {
    let faults = Faults()
    let app = try await App.start(options: through(faults))
    let resource = try asked(app)
    let token = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token().reveal()
    faults.state.change { $0.down = true }
    #expect(await refused(resource, token) == .serverUnavailable)
}

@Test("refuses an active token for another API") private func RefusesAnActiveTokenForAnotherAPI() async throws {
    let app = try await App.start()
    let resource = try asked(app)
    let other = try await app.auth.tokens.service(resource: ZitadelResourceUrl("https://other.example.com"))
        .token().reveal()
    #expect(await refused(resource, other) == .tokenInvalid)
}
