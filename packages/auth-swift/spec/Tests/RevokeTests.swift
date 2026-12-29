import Foundation
import Testing
import ZitadelAuth

@Test private func AJobRevokesItsToken() async throws {
    let app = try await App.start()
    let token = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token()
    try await app.auth.tokens.revoke(token)
}

@Test("ends the session although the token could not be revoked") private func ASessionEndsWhenItsTokenCannotBeRevoked() async throws {
    let faults = Faults()
    let app = try await App.start(options: through(faults))
    try app.protect()
    _ = try await app.get("/orders")
    faults.state.change { $0.down = true }
    _ = try await app.send("/auth/logout", method: "POST", jar: app.jar)
    #expect(try await app.send("/orders", jar: app.jar).status == 302)
}

@Test private func ATokenThatCannotBeRevokedIsReported() async throws {
    let faults = Faults()
    let app = try await App.start(options: through(faults))
    let token = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token()
    faults.state.change { $0.down = true }
    #expect(await errorCode { try await app.auth.tokens.revoke(token) } == .serverUnavailable)
}
