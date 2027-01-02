import Testing

@testable import ZitadelAuth

private struct Down: ZitadelCache {
    struct Failure: Error {}
    func get(_ key: String) async throws -> String? { throw Failure() }
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws { throw Failure() }
    func addIfAbsent(_ key: String, lifeSeconds: Int) async throws -> Bool { throw Failure() }
    func addWithinLimit(_ key: String, lifeSeconds: Int, quota: ZitadelQuota) async throws
        -> ZitadelAddOutcome
    {
        throw Failure()
    }
}

@Suite private struct ReplayGuard {
    @Test func acceptsAValueOnceForEachKind() async throws {
        let once = ZitadelReplayGuard(try ZitadelMemoryCache())
        #expect(try await once.first("a", "v", lifeSeconds: 60))
        #expect(try await !once.first("a", "v", lifeSeconds: 60))
        #expect(try await once.first("b", "v", lifeSeconds: 60))
    }

    @Test func refusesANewValueOfAnOwnerAtTheLimit() async throws {
        let once = ZitadelReplayGuard(try ZitadelMemoryCache())
        let quota = ZitadelQuota(owner: "alice", limit: 1)
        #expect(try await once.first("jti", "a", lifeSeconds: 60, quota: quota))
        #expect(
            await errorCode { _ = try await once.first("jti", "b", lifeSeconds: 60, quota: quota) }
                == "proof_limit_reached")
        #expect(try await !once.first("jti", "a", lifeSeconds: 60, quota: quota))
    }

    @Test func failsClosedWhenTheCacheFails() async {
        let once = ZitadelReplayGuard(Down())
        #expect(await errorCode { _ = try await once.first("a", "v", lifeSeconds: 60) } == "store_unavailable")
    }

    @Test func failsClosedWhenTheCacheIsFull() async throws {
        let once = ZitadelReplayGuard(try ZitadelMemoryCache(maxEntries: 1))
        #expect(try await once.first("jti", "a", lifeSeconds: 60))
        #expect(await errorCode { _ = try await once.first("jti", "b", lifeSeconds: 60) } == "store_unavailable")
    }
}
