import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

@Test private func MemoryTokenStore() async throws {
    try await passes(zitadelTokenStoreContract { ZitadelMemoryTokenStore() })
}

private struct ReusableTokenStore: ZitadelTokenStore {
    let store = ZitadelMemoryTokenStore()
    func get(_ key: String) async throws -> String? { try await store.get(key) }
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws {
        try await store.put(key, value, lifeSeconds: lifeSeconds)
    }
    func take(_ key: String) async throws -> String? { try await store.get(key) }
}

@Test private func FindsATokenStoreThatGivesAValueTwice() async {
    #expect(await failure(zitadelTokenStoreContract { ReusableTokenStore() }.first) == "take gives a value twice")
}
