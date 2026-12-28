import Foundation
import Testing
import ZitadelAuth

private struct Counting: ZitadelCache {
    let reads = Locked(0)
    let cache: ZitadelMemoryCache

    func get(_ key: String) async throws -> String? {
        reads.change { $0 += 1 }
        return await cache.get(key)
    }
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws {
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

private final class Closed: ZitadelGuardInterface {
    func decide(_ request: ZitadelHttpRequest, context: ZitadelGuardContext) async -> ZitadelGuardResult {
        .refuse(ZitadelRefuse(status: 418, code: .permissionMissing))
    }
}

@Test private func TheCacheOfTheApplicationIsUsed() async throws {
    let cache = Counting(cache: try ZitadelMemoryCache())
    let app = try await App.start(options: ZitadelAuthOptions(services: ZitadelServices(cache: cache)))
    try await app.auth.ready()
    #expect(cache.reads.value > 0)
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
