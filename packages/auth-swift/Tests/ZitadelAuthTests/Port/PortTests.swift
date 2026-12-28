import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private func setup(_ maxEntries: Int = 10) throws -> (ZitadelMemoryCache, ZitadelFixedClock) {
    let clock = ZitadelFixedClock()
    return (try ZitadelMemoryCache(maxEntries: maxEntries, clock: clock), clock)
}

private let full = "store_unavailable"

@Test private func MemoryCacheExpires() async throws {
    let (cache, clock) = try setup()
    try await cache.put("a", "1", lifeSeconds: 10)
    #expect(await cache.get("a") == "1")
    clock.advance(10)
    #expect(await cache.get("a") == nil)
}

@Test private func MemoryCacheAddIfAbsent() async throws {
    let (cache, clock) = try setup()
    #expect(try await cache.addIfAbsent("a", lifeSeconds: 10))
    #expect(try await !cache.addIfAbsent("a", lifeSeconds: 10))
    clock.advance(11)
    #expect(try await cache.addIfAbsent("a", lifeSeconds: 10))
}

@Suite private struct MemoryCacheRefusesWhenFull {
    @Test func dropsTheOldestEntryOnPutButFailsClosedOnAdd() async throws {
        let (cache, _) = try setup(1)
        try await cache.put("a", "1", lifeSeconds: 10)
        #expect(await errorCode { _ = try await cache.addIfAbsent("b", lifeSeconds: 10) } == full)
        try await cache.put("b", "2", lifeSeconds: 10)
        #expect(await cache.get("a") == nil)
        #expect(await cache.get("b") == "2")
    }

    @Test func neverEvictsAMarkerToMakeRoomForAValue() async throws {
        let (cache, _) = try setup(1)
        _ = try await cache.addIfAbsent("used", lifeSeconds: 10)
        #expect(await errorCode { try await cache.put("b", "2", lifeSeconds: 10) } == full)
        #expect(try await !cache.addIfAbsent("used", lifeSeconds: 10))
    }

    @Test func freesExpiredEntriesBeforeItRefuses() async throws {
        let (cache, clock) = try setup(1)
        _ = try await cache.addIfAbsent("a", lifeSeconds: 1)
        clock.advance(2)
        #expect(try await cache.addIfAbsent("b", lifeSeconds: 1))
    }

    // The memory cache never waits, so there is no call that a cancellation could end.
    @Test func refusesABadSize() {
        #expect(throws: ZitadelAuthError.self) { _ = try ZitadelMemoryCache(maxEntries: 0) }
    }
}

@Suite private struct MemoryCacheLimitsAnOwner {
    private let quota = ZitadelQuota(owner: "alice", limit: 2)

    private func add(_ cache: ZitadelMemoryCache, _ key: String, _ life: Int, _ quota: ZitadelQuota) async throws
        -> ZitadelAddOutcome
    {
        try await cache.addWithinLimit(key, lifeSeconds: life, quota: quota)
    }

    @Test func refusesANewKeyAtTheLimitAndStillFindsAUsedOne() async throws {
        let (cache, _) = try setup()
        #expect(try await add(cache, "a", 10, quota) == .added)
        #expect(try await add(cache, "b", 10, quota) == .added)
        #expect(try await add(cache, "c", 10, quota) == .overLimit)
        #expect(try await add(cache, "a", 10, quota) == .present)
    }

    @Test func doesNotLimitAnotherOwner() async throws {
        let (cache, _) = try setup()
        _ = try await add(cache, "a", 10, ZitadelQuota(owner: "alice", limit: 1))
        #expect(try await add(cache, "b", 10, ZitadelQuota(owner: "bob", limit: 1)) == .added)
    }

    @Test func freesRoomAsKeysExpire() async throws {
        let (cache, clock) = try setup()
        _ = try await add(cache, "a", 1, quota)
        _ = try await add(cache, "b", 5, quota)
        clock.advance(1)
        #expect(try await add(cache, "c", 10, quota) == .added)
        #expect(try await add(cache, "d", 10, quota) == .overLimit)
        clock.advance(4)
        #expect(try await add(cache, "d", 10, quota) == .added)
    }

    @Test func failsClosedWhenTheWholeCacheIsFull() async throws {
        let (cache, _) = try setup(1)
        _ = try await add(cache, "a", 10, quota)
        #expect(await errorCode { _ = try await add(cache, "b", 10, quota) } == full)
    }
}

private actor Log {
    private(set) var lines: [String] = []
    private var open = false
    private var waiting: [CheckedContinuation<Void, Never>] = []
    func add(_ line: String) { lines.append(line) }
    func release() {
        open = true
        waiting.forEach { $0.resume() }
        waiting = []
    }
    /// Waits until `release`.
    func gate() async {
        if !open { await withCheckedContinuation { waiting.append($0) } }
    }
}

private func run<T: Sendable>(
    _ locker: ZitadelMemoryLocker, wait: Double = 5, _ job: @escaping @Sendable () async throws -> T
) async throws -> T {
    try await locker.withLock("k", leaseSeconds: 5, waitSeconds: wait, job)
}

/// A job that holds the lock until the log is released.
private func holder(_ locker: ZitadelMemoryLocker, _ log: Log) async throws -> Task<Void, any Error> {
    let task = Task {
        try await run(locker) {
            await log.add("held")
            await log.gate()
        }
    }
    while await log.lines.isEmpty { try await Task.sleep(for: .milliseconds(1)) }
    return task
}

@Suite private struct MemoryLockerRunsOneAtATime {
    @Test func runsOneJobAtATimeForAKey() async throws {
        let locker = ZitadelMemoryLocker()
        let log = Log()
        let job = { @Sendable (name: String) async throws in
            try await run(locker) {
                await log.add("start \(name)")
                try await Task.sleep(for: .milliseconds(5))
                await log.add("end \(name)")
            }
        }
        async let a: Void = job("a")
        async let b: Void = job("b")
        _ = try await (a, b)
        let lines = await log.lines
        #expect(
            lines == ["start a", "end a", "start b", "end b"] || lines == ["start b", "end b", "start a", "end a"])
    }

    @Test func releasesTheLockWhenAJobFails() async throws {
        let locker = ZitadelMemoryLocker()
        await #expect(throws: CancellationError.self) { try await run(locker) { throw CancellationError() } }
        #expect(try await run(locker) { 1 } == 1)
    }

    @Test func runsFiftyJobsOfOneKey() async throws {
        let locker = ZitadelMemoryLocker()
        let log = Log()
        try await withThrowingTaskGroup(of: Void.self) { group in
            for _ in 0..<50 { group.addTask { try await run(locker) { await log.add("ran") } } }
            try await group.waitForAll()
        }
        #expect(await log.lines.count == 50)
    }
}

@Suite private struct MemoryLockerWaiterGivesUp {
    @Test func givesTryAgainWhenTheWaitRunsOut() async throws {
        let locker = ZitadelMemoryLocker()
        let log = Log()
        let first = try await holder(locker, log)
        #expect(await errorCode { _ = try await run(locker, wait: 0.01) { 1 } } == "try_again")
        let later = Task { try await run(locker) { 2 } }
        await log.release()
        try await first.value
        #expect(try await later.value == 2)
    }

    @Test(arguments: ["timeout", "cancel"])
    func keepsTheLockAfterAWaiterGivesUpOn(_ how: String) async throws {
        let locker = ZitadelMemoryLocker()
        let log = Log()
        let first = try await holder(locker, log)
        let quitter = Task { try await run(locker, wait: how == "timeout" ? 0.01 : 5) { 1 } }
        if how == "cancel" { quitter.cancel() }
        await #expect(throws: (any Error).self) { _ = try await quitter.value }
        let later = Task { try await run(locker) { await log.add("later") } }
        try await Task.sleep(for: .milliseconds(10))
        #expect(await log.lines == ["held"])
        await log.release()
        try await first.value
        try await later.value
        #expect(await log.lines == ["held", "later"])
    }

    @Test func stopsWaitingWhenTheCallerCancels() async throws {
        let locker = ZitadelMemoryLocker()
        let log = Log()
        let first = try await holder(locker, log)
        let second = Task { try await run(locker) { 1 } }
        second.cancel()
        await #expect(throws: CancellationError.self) { _ = try await second.value }
        await log.release()
        try await first.value
    }
}

@Suite private struct WithDefaults {
    @Test func fillsTheDefaults() {
        let services = ZitadelServices()
        #expect(services.timeout == 10)
        #expect(services.random is ZitadelSystemRandom)
        #expect(services.clock is ZitadelSystemClock)
        #expect(services.locker is ZitadelMemoryLocker)
    }

    @Test func keepsWhatWasPassed() {
        let services = ZitadelServices(http: always(200, .null), timeout: 0.001)
        #expect(services.http is ZitadelClosureHttpClient)
        #expect(services.timeout == 0.001)
    }
}

private final class Events: @unchecked Sendable {
    private let lock = NSLock()
    private var found: [String] = []
    var names: [String] { lock.withLock { found } }
    func add(_ event: ZitadelEvent) { lock.withLock { found.append(event.name) } }
}

// Swift has one observer in the services for what Node publishes on diagnostics channels.
@Suite private struct Observe {
    @Test func runsTheWorkUnchangedWhenNothingListens() async throws {
        _ = try await ZitadelServices().cache.get("zitadel:keys:none")
    }

    @Test func publishesTheOperationToAListener() async throws {
        let events = Events()
        let services = ZitadelServices(observer: { events.add($0) })
        _ = try await services.cache.get("zitadel:keys:none")
        #expect(events.names == ["cache"])
    }
}
