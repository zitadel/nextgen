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
    try await app.send("/orders", headers: [("cookie", app.jar.header)]).status
}

private func expiringOn(_ clock: ZitadelFixedClock) async throws -> (App, Faults) {
    let faults = Faults()
    let services = ZitadelServices(http: faults, clock: clock)
    let app = try await App.start("short", options: ZitadelAuthOptions(services: services))
    try app.protect()
    #expect(try await app.get("/orders").text == "ada")
    return (app, faults)
}

@Test private func ARefusedRenewalOfAnExpiredTokenAsksToTryAgain() async throws {
    let clock = ZitadelFixedClock(Date())
    let (app, faults) = try await expiringOn(clock)
    faults.state.change { $0.refuse = true }
    clock.advance(21)
    #expect(try await again(app) == 503)
}

@Test private func ARefusedRenewalEndsACookieSessionAMinuteAfterItsTokenExpired() async throws {
    let clock = ZitadelFixedClock(Date())
    let (app, faults) = try await expiringOn(clock)
    faults.state.change { $0.refuse = true }
    clock.advance(81)
    #expect(try await again(app) == 302)
}

@Test private func RequestsAtTheSameTimeRenewOnce() async throws {
    let (app, faults) = try await expiring()
    faults.state.change { $0.renewals = 0 }
    let statuses = try await withThrowingTaskGroup(of: Int.self) { group in
        for _ in 0..<5 { group.addTask { try await again(app) } }
        return try await group.reduce(into: Set<Int>()) { $0.insert($1) }
    }
    #expect(statuses == [200])
    #expect(faults.state.value.renewals == 1)
}

@Test private func ARefusedRenewalKeepsACookieSessionWhileItsTokenLasts() async throws {
    let (app, faults) = try await expiring()
    faults.state.change { $0.refuse = true }
    #expect(try await again(app) == 200)
}

@Test private func AServerOutageKeepsTheSession() async throws {
    let (app, faults) = try await expiring()
    faults.state.change { $0.down = true }
    #expect(try await again(app) == 200)
    faults.state.change { $0.down = false }
    #expect(try await app.get("/orders").text == "ada")
}
