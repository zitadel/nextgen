import Foundation
import Testing
import ZitadelAuth
import ZitadelAuthTestKit

// A login whose access token is due for a renewal.
private func expiring() async throws -> (App, Faults) {
    let faults = Faults()
    let app = try await App.start("short", options: through(faults))
    try app.protect()
    #expect(try await app.get("/orders").text == "ada")
    return (app, faults)
}

private func again(_ app: App) async throws -> Int {
    try await app.send("/orders", headers: [("cookie", app.jar.header), ("accept", "text/html")]).status
}

private func expiringOn(_ clock: ZitadelFixedClock) async throws -> (App, Faults) {
    let faults = Faults()
    let services = ZitadelServices(http: faults, clock: clock)
    let app = try await App.start("short", options: ZitadelAuthOptions(services: services))
    try app.protect()
    #expect(try await app.get("/orders").text == "ada")
    return (app, faults)
}

@Test("asks to try again in the minute after a refused token expired") private func AsksToTryAgainInTheMinuteAfterARefusedTokenExpired() async throws {
    let clock = ZitadelFixedClock(Date())
    let (app, faults) = try await expiringOn(clock)
    faults.state.change { $0.refuse = true }
    clock.advance(21)
    #expect(try await again(app) == 503)
}

@Test("ends a cookie session that cannot be renewed a minute after its token expired") private func EndsACookieSessionThatCannotBeRenewedAMinuteAfterItsTokenExpired() async throws {
    let clock = ZitadelFixedClock(Date())
    let (app, faults) = try await expiringOn(clock)
    faults.state.change { $0.refuse = true }
    clock.advance(81)
    #expect(try await again(app) == 302)
}

@Test("renews once for parallel requests") private func RenewsOnceForParallelRequests() async throws {
    let (app, faults) = try await expiring()
    faults.state.change { $0.renewals = 0 }
    let statuses = try await withThrowingTaskGroup(of: Int.self) { group in
        for _ in 0..<5 { group.addTask { try await again(app) } }
        return try await group.reduce(into: Set<Int>()) { $0.insert($1) }
    }
    #expect(statuses == [200])
    #expect(faults.state.value.renewals == 1)
}

@Test("keeps a cookie session while its refused token still lasts") private func KeepsACookieSessionWhileItsRefusedTokenStillLasts() async throws {
    let (app, faults) = try await expiring()
    faults.state.change { $0.refuse = true }
    #expect(try await again(app) == 200)
}

@Test("keeps the session when the server cannot be reached") private func KeepsTheSessionWhenTheServerCannotBeReached() async throws {
    let (app, faults) = try await expiring()
    faults.state.change { $0.down = true }
    #expect(try await again(app) == 200)
    faults.state.change { $0.down = false }
    #expect(try await app.get("/orders").text == "ada")
}

@Test("renews a token that is due") private func RenewsATokenThatIsDue() async throws {
    let (app, _) = try await expiring()
    let before = app.jar.header
    #expect(try await app.send("/orders", jar: app.jar).status == 200)
    #expect(app.jar.header != before)
}

@Test("keeps a token that is not due") private func KeepsATokenThatIsNotDue() async throws {
    let app = try await App.start()
    try app.protect()
    _ = try await app.get("/orders")
    let before = app.jar.header
    #expect(try await app.send("/orders", jar: app.jar).status == 200)
    #expect(app.jar.header == before)
}

@Test("answers 503 during an outage after the token expired") private func Answers503DuringAnOutageAfterTheTokenExpired() async throws {
    let clock = ZitadelFixedClock(Date())
    let (app, faults) = try await expiringOn(clock)
    clock.advance(21)
    faults.state.change { $0.down = true }
    #expect(try await app.send("/orders", jar: app.jar).status == 503)
    #expect(app.jar.header.contains("session"))
}
