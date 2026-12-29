import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

@Test private func MemoryTokenStore() async throws {
    let clock = ZitadelFixedClock()
    let store = ZitadelMemoryTokenStore(clock: clock)
    await store.put("a", "1", lifeSeconds: 10)
    #expect(await store.take("a") == "1")
    #expect(await store.take("a") == nil)
    await store.put("b", "2", lifeSeconds: 10)
    clock.advance(10)
    #expect(await store.get("b") == nil)
}

private func filled() async -> ZitadelMemoryTokenStore {
    let store = ZitadelMemoryTokenStore()
    await store.put(owner: "bob", "other", "1", lifeSeconds: 60)
    for index in 0..<100 { await store.put(owner: "ada", "k\(index)", "1", lifeSeconds: 60) }
    return store
}

@Test private func memoryTokenStoreDropsTheOldestRecordOfAUserAtTheLimitOfTheUser() async {
    let store = await filled()
    await store.put(owner: "ada", "k100", "1", lifeSeconds: 60)
    #expect(await store.get("k0") == nil)
    #expect(await store.get("k1") == "1")
    #expect(await store.get("other") == "1")
}

@Test private func memoryTokenStoreDropsNothingWhenARecordIsWrittenAgain() async {
    let store = await filled()
    await store.put(owner: "ada", "k99", "2", lifeSeconds: 60)
    #expect(await store.get("k0") == "1")
}

@Test private func memoryTokenStoreFreesThePlaceOfATakenRecord() async {
    let store = await filled()
    _ = await store.take("k50")
    await store.put(owner: "ada", "k100", "1", lifeSeconds: 60)
    #expect(await store.get("k0") == "1")
}

@Test private func memoryTokenStoreDropsTheOldestRecordAtTheTotalLimit() async {
    let store = ZitadelMemoryTokenStore()
    for index in 0...100_000 { await store.put("k\(index)", "1", lifeSeconds: 60) }
    #expect(await store.get("k0") == nil)
    #expect(await store.get("k1") == "1")
}
