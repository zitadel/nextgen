import Foundation
import Testing
import ZitadelAuth
import ZitadelAuthTestKit

@Test("writes the renewed tokens back to the cookie") private func WritesTheRenewedTokensBackToTheCookie() async throws {
    let app = try await App.start("short")
    try app.protect()
    _ = try await app.get("/orders")
    let answer = try await app.get("/orders")
    #expect(answer.status == 200)
    #expect(answer.text == "ada")
    #expect(!answer.headers.values("set-cookie").isEmpty)
}

@Test private func TheUserStaysLoggedInAfterTheAccessTokenExpired() async throws {
    let clock = ZitadelFixedClock(Date())
    let app = try await App.start(
        "short", options: ZitadelAuthOptions(services: ZitadelServices(clock: clock)))
    try app.protect()
    _ = try await app.get("/orders")
    clock.advance(25)
    #expect(try await app.get("/orders").text == "ada")
}
