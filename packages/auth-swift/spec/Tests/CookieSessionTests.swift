import Foundation
import Testing
import ZitadelAuth
import ZitadelAuthTestKit

@Test("renews an expiring token") private func RenewsAnExpiringToken() async throws {
    let app = try await App.start("short")
    try app.protect()
    let first = try await app.get("/orders").headers["x-token"]
    let answer = try await app.get("/orders")
    #expect(answer.text == "ada")
    #expect(answer.headers["x-token"] != nil)
    #expect(answer.headers["x-token"] != first)
}

@Test("keeps the tokens of a stored session on the server") private func KeepsTheTokensOfAStoredSessionOnTheServer() async throws {
    let app = try await stored()
    try app.protect()
    _ = try await app.get("/orders")
    #expect(try await app.get("/orders").text == "ada")
    let cookies = app.jar.cookies.value
    #expect(cookies.count == 1)
    #expect(cookies.values.allSatisfy { $0.count <= 200 })
}

@Test private func AChangedCookieIsNotASession() async throws {
    let app = try await App.start()
    try app.protect()
    _ = try await app.get("/orders")
    let changed = app.jar.cookies.value.map { "\($0.key)=x\($0.value)" }.joined(separator: "; ")
    #expect(try await app.send("/orders", headers: [("cookie", changed)]).status == 302)
}

private func outlive(_ app: App, _ clock: ZitadelFixedClock) async throws {
    for _ in 0..<30 {
        clock.advance(3000)
        _ = try await app.send("/orders", jar: app.jar)
    }
}

@Test("ends after its maximum life although it was used") private func EndsAfterItsMaximumLifeAlthoughItWasUsed() async throws {
    let clock = ZitadelFixedClock(Date())
    let app = try await App.start(options: ZitadelAuthOptions(services: ZitadelServices(clock: clock)))
    try app.protect()
    _ = try await app.get("/orders")
    try await outlive(app, clock)
    #expect(try await app.send("/orders", jar: app.jar).status == 302)
}

@Test("ends after the idle limit") private func EndsAfterTheIdleLimit() async throws {
    let clock = ZitadelFixedClock(Date())
    let app = try await App.start(options: ZitadelAuthOptions(services: ZitadelServices(clock: clock)))
    try app.protect()
    _ = try await app.get("/orders")
    clock.advance(48 * 3600)
    #expect(try await app.send("/orders", headers: [("cookie", app.jar.header)]).status == 302)
}
