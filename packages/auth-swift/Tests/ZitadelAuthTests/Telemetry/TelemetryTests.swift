import Foundation
import Testing

@testable import ZitadelAuth

@Test("names seven different metrics of the library") private func MetricNames() {
    let names = [
        ZitadelAttributes.metricDuration, ZitadelAttributes.metricTokenRequests,
        ZitadelAttributes.metricSessionRenewals, ZitadelAttributes.metricGuardResults,
        ZitadelAttributes.metricKeysFetches, ZitadelAttributes.metricCacheLookups,
        ZitadelAttributes.metricProofsRepeated,
    ]
    #expect(Set(names).count == 7)
    for name in names { #expect(name.hasPrefix("zitadel.auth.")) }
}

private final class EventRecorder: @unchecked Sendable {
    private let lock = NSLock()
    private var found: [ZitadelEvent] = []
    var events: [ZitadelEvent] { lock.withLock { found } }
    func add(_ event: ZitadelEvent) { lock.withLock { found.append(event) } }
}

@Test private func countsCacheLookupsAndRepeatedProofs() async throws {
    let recorder = EventRecorder()
    let cache = ZitadelServices(observer: { recorder.add($0) }).cache
    _ = try await cache.get("zitadel:token:x")
    _ = try await cache.addIfAbsent("zitadel:replay:webhook:x", lifeSeconds: 60)
    _ = try await cache.addIfAbsent("zitadel:replay:webhook:x", lifeSeconds: 60)
    let quota = ZitadelQuota(owner: "alice", limit: 1)
    _ = try await cache.addWithinLimit("zitadel:replay:dpop:x", lifeSeconds: 60, quota: quota)
    _ = try await cache.addWithinLimit("zitadel:replay:dpop:x", lifeSeconds: 60, quota: quota)
    _ = try await cache.addWithinLimit("zitadel:replay:dpop:y", lifeSeconds: 60, quota: quota)
    #expect(recorder.events.map(\.name) == ["cache", "repeated", "repeated"])
    #expect(
        recorder.events.map(\.attributes) == [
            ["kind": "token", "result": "miss"], ["kind": "webhook"], ["kind": "dpop"],
        ])
}
