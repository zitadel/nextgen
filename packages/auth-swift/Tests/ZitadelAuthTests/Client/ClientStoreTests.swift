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
