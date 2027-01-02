import Foundation
import Testing
import ZitadelAuth

/// A store that answers with an error once `down` is set.
struct FailingStore: ZitadelUserSessionStore {
    let base = ZitadelMemoryStore()
    let down = Locked(false)

    func create(_ record: ZitadelUserSessionRecord) async throws { try await base.create(record) }

    func read(_ id: ZitadelSessionId) async throws -> ZitadelUserSessionRecord? {
        if down.value { throw URLError(.cannotConnectToHost) }
        return await base.read(id)
    }

    func updateIfPresent(_ record: ZitadelUserSessionRecord) async throws -> Bool {
        await base.updateIfPresent(record)
    }

    func delete(_ id: ZitadelSessionId) async throws { await base.delete(id) }
}

@Test("is gone after logout even with the old cookie") private func IsGoneAfterLogoutEvenWithTheOldCookie() async throws {
    let app = try await stored()
    try app.protect()
    _ = try await app.get("/orders")
    let cookie = app.jar.header
    _ = try await app.send("/auth/logout", method: "POST", jar: app.jar)
    let again = try await app.send("/orders", headers: [("cookie", cookie), ("accept", "text/html")])
    #expect(again.status == 302)
}

@Test("answers 503 and keeps the cookie") private func Answers503AndKeepsTheCookie() async throws {
    let store = FailingStore()
    let source = ZitadelStoredSession(
        store: store, sealer: try ZitadelSealer([ZitadelSecret(seal)]), lifetime: try lifetime(), secure: false)
    let app = try await App.start(options: ZitadelAuthOptions(sessionSource: source))
    try app.protect()
    _ = try await app.send(try await app.callback(), jar: app.jar)
    store.down.change { $0 = true }
    #expect(try await app.send("/orders", jar: app.jar).status == 503)
}

@Test("forgets a session that the store no longer holds") private func ForgetsASessionThatTheStoreNoLongerHolds() async throws {
    let app = try await stored()
    try app.protect()
    _ = try await app.send(try await app.callback(), jar: app.jar)
    let cookie = app.jar.header
    let other = try await stored()
    try other.protect()
    let again = try await other.send("/orders", headers: [("cookie", cookie), ("accept", "text/html")])
    #expect(again.status == 302)
}
