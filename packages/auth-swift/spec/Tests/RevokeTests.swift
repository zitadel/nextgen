import Foundation
import Testing
import ZitadelAuth

@Test("tells the server to drop the token") private func TellsTheServerToDropTheToken() async throws {
    let faults = Faults()
    let app = try await App.start(options: through(faults))
    let token = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token()
    try await app.auth.tokens.revoke(token)
    #expect(faults.state.value.revocations == 1)
}

@Test("revokes the refresh token of the session") private func RevokesTheRefreshTokenOfTheSession() async throws {
    let faults = Faults()
    let app = try await App.start(options: through(faults))
    try app.protect()
    _ = try await app.get("/orders")
    let request = ZitadelHttpRequest(url: "\(app.url)/bye", headers: ["cookie": app.jar.header])
    _ = try await app.auth.logout.start(request, ZitadelLogoutStartOptions(revokeTokens: true))
    #expect(faults.state.value.revocations > 0)
}

@Test("revokes the tokens at the logout route") private func RevokesTheTokensAtTheLogoutRoute() async throws {
    let faults = Faults()
    let app = try await App.start(options: through(faults))
    try app.protect()
    _ = try await app.get("/orders")
    _ = try await app.send("/auth/logout", method: "POST", jar: app.jar)
    #expect(faults.state.value.revocations > 0)
}

@Test("ends the session although the token could not be revoked") private func EndsTheSessionAlthoughTheTokenCouldNotBeRevoked() async throws {
    let faults = Faults()
    let app = try await App.start(options: through(faults))
    try app.protect()
    _ = try await app.get("/orders")
    faults.state.change { $0.down = true }
    _ = try await app.send("/auth/logout", method: "POST", jar: app.jar)
    #expect(try await app.send("/orders", headers: [("accept", "text/html")], jar: app.jar).status == 302)
}

@Test private func ATokenThatCannotBeRevokedIsReported() async throws {
    let faults = Faults()
    let app = try await App.start(options: through(faults))
    let token = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token()
    faults.state.change { $0.down = true }
    #expect(await errorCode { try await app.auth.tokens.revoke(token) } == .serverUnavailable)
}

@Test("fails when the server refuses to revoke") private func FailsWhenTheServerRefusesToRevoke() async throws {
    let faults = Faults()
    let app = try await App.start(options: through(faults))
    let token = try await app.auth.tokens.service(resource: ZitadelResourceUrl(api)).token()
    faults.state.change { $0.refuseRevoke = true }
    #expect(await errorCode { try await app.auth.tokens.revoke(token) } == .serverRefused)
}
