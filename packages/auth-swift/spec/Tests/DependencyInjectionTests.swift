import Foundation
import Testing
import ZitadelAuth

private struct Counting: ZitadelCache {
    let writes = Locked(0)
    let cache: ZitadelMemoryCache

    func get(_ key: String) async throws -> String? {
        await cache.get(key)
    }
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws {
        writes.change { $0 += 1 }
        try await cache.put(key, value, lifeSeconds: lifeSeconds)
    }
    func addIfAbsent(_ key: String, lifeSeconds: Int) async throws -> Bool {
        try await cache.addIfAbsent(key, lifeSeconds: lifeSeconds)
    }
    func addWithinLimit(_ key: String, lifeSeconds: Int, quota: ZitadelQuota) async throws
        -> ZitadelAddOutcome
    {
        try await cache.addWithinLimit(key, lifeSeconds: lifeSeconds, quota: quota)
    }
}

private struct Recording: ZitadelLoginHook {
    let seen: Locked<[String]>

    func afterLogin(_ session: ZitadelUserSession) async throws -> ZitadelUserSession {
        seen.change { $0.append(session.userId.value) }
        return session
    }
}

private struct Refusing: ZitadelLoginHook {
    func afterLogin(_ session: ZitadelUserSession) async throws -> ZitadelUserSession {
        throw ZitadelAuthError(.loginRefused)
    }
}

private final class Closed: ZitadelGuardInterface {
    func decide(_ request: ZitadelHttpRequest, context: ZitadelGuardContext) async -> ZitadelGuardResult {
        .refuse(ZitadelRefuse(status: 418, code: .permissionMissing))
    }
}

@Test("uses the cache and the login hook of the application")
private func UsesTheCacheAndTheLoginHookOfTheApplication() async throws {
    let cache = Counting(cache: try ZitadelMemoryCache())
    let hook = Recording(seen: Locked([]))
    let options = ZitadelAuthOptions(services: ZitadelServices(cache: cache), loginHooks: [hook])
    let app = try await App.start(options: options)
    try app.protect()
    _ = try await app.get("/orders")
    #expect(hook.seen.value.contains("ada"))
    #expect(cache.writes.value > 0)
}

@Test("ends a login that the hook refuses") private func EndsALoginThatTheHookRefuses() async throws {
    let app = try await App.start(options: ZitadelAuthOptions(loginHooks: [Refusing()]))
    try app.protect()
    #expect(try await app.get("/orders").status == 403)
    #expect(!app.jar.header.contains("session"))
}

@Test private func AGuardOfTheApplicationWorksLikeABuiltInOne() async throws {
    let app = try await App.start()
    try app.protect("/closed", Closed())
    #expect(try await app.get("/closed").status == 418)
}

@Test private func AServiceTokenSourceIsBuiltFromItsParts() async throws {
    let auth = try await App.start().auth
    let tokens = try ZitadelTokens(client: auth.tokenClient, services: auth.services, clientId: "test-client")
    #expect(try await !tokens.service().token().reveal().isEmpty)
}
