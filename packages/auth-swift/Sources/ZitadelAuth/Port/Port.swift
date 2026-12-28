import Foundation

/// The store that the instances of an application share.
public protocol ZitadelCache: Sendable {
    func get(_ key: String) async throws -> String?
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws
    /// Returns `false` when the key is there. It never drops another entry that it added this way.
    func addIfAbsent(_ key: String, lifeSeconds: Int) async throws -> Bool
}

public protocol ZitadelClock: Sendable {
    func now() -> Date
}

public struct ZitadelSystemClock: ZitadelClock {
    public init() {}
    public func now() -> Date { Date() }
}

public protocol ZitadelRandom: Sendable {
    func bytes(_ count: Int) -> Data
}

public struct ZitadelSystemRandom: ZitadelRandom {
    public init() {}
    public func bytes(_ count: Int) -> Data {
        var generator = SystemRandomNumberGenerator()
        return Data((0..<count).map { _ in UInt8.random(in: .min ... .max, using: &generator) })
    }
}

/// Runs one job at a time for each key.
public protocol ZitadelLocker: Sendable {
    func withLock<T: Sendable>(
        _ key: String, leaseSeconds: Double, waitSeconds: Double, _ job: @Sendable () async throws -> T
    ) async throws -> T
}

/// A cache in the memory of one process. When it is full it drops the oldest value, and it
/// refuses a new marker of `addIfAbsent` rather than forget one.
public actor ZitadelMemoryCache: ZitadelCache {
    private struct Entry {
        let value: String
        let until: Date
        let marker: Bool
        let order: Int
    }

    private var entries: [String: Entry] = [:]
    private var next = 0
    private let clock: any ZitadelClock
    private let maxEntries: Int

    public init(maxEntries: Int = 100_000, clock: any ZitadelClock = ZitadelSystemClock()) throws {
        guard maxEntries >= 1 else { throw ZitadelAuthError.config("maxEntries") }
        self.maxEntries = maxEntries
        self.clock = clock
    }

    init(clock: any ZitadelClock) {
        maxEntries = 100_000
        self.clock = clock
    }

    public func get(_ key: String) -> String? { live(key)?.value }

    public func put(_ key: String, _ value: String, lifeSeconds: Int) throws {
        entries[key] = nil
        sweep()
        if entries.count >= maxEntries {
            guard let oldest = entries.filter({ !$0.value.marker }).min(by: { $0.value.order < $1.value.order })
            else { throw ZitadelAuthError(.storeUnavailable) }
            entries[oldest.key] = nil
        }
        store(key, value, lifeSeconds, marker: false)
    }

    public func addIfAbsent(_ key: String, lifeSeconds: Int) throws -> Bool {
        if live(key) != nil { return false }
        sweep()
        guard entries.count < maxEntries else { throw ZitadelAuthError(.storeUnavailable) }
        store(key, "", lifeSeconds, marker: true)
        return true
    }

    private func store(_ key: String, _ value: String, _ life: Int, marker: Bool) {
        next += 1
        entries[key] = Entry(
            value: value, until: clock.now().addingTimeInterval(Double(life)), marker: marker, order: next)
    }

    private func live(_ key: String) -> Entry? {
        guard let entry = entries[key] else { return nil }
        if entry.until <= clock.now() {
            entries[key] = nil
            return nil
        }
        return entry
    }

    private func sweep() {
        guard entries.count >= maxEntries else { return }
        for key in Array(entries.keys) { _ = live(key) }
    }
}

/// A locker in the memory of one process. A waiter that gives up gets `tryAgain`.
public actor ZitadelMemoryLocker: ZitadelLocker {
    private var held: Set<String> = []
    private var waiting: [String: [(id: Int, resume: CheckedContinuation<Void, any Error>)]] = [:]
    private var next = 0

    public init() {}

    public nonisolated func withLock<T: Sendable>(
        _ key: String, leaseSeconds: Double, waitSeconds: Double, _ job: @Sendable () async throws -> T
    ) async throws -> T {
        try Task.checkCancellation()
        try await acquire(key, waitSeconds: waitSeconds)
        do {
            // The job is cancelled when its lease ends.
            let result = try await withDeadline(leaseSeconds, ZitadelAuthError(.tryAgain), job)
            await release(key)
            return result
        } catch {
            await release(key)
            throw error
        }
    }

    private func acquire(_ key: String, waitSeconds: Double) async throws {
        if held.insert(key).inserted { return }
        next += 1
        let id = next
        let timer = Task {
            try await Task.sleep(for: .seconds(waitSeconds))
            self.give(up: key, id, ZitadelAuthError(.tryAgain))
        }
        defer { timer.cancel() }
        try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { (continuation: CheckedContinuation<Void, any Error>) in
                if Task.isCancelled {
                    continuation.resume(throwing: CancellationError())
                } else {
                    waiting[key, default: []].append((id, continuation))
                }
            }
        } onCancel: {
            Task { await self.give(up: key, id, CancellationError()) }
        }
    }

    private func give(up key: String, _ id: Int, _ error: any Error) {
        guard let index = waiting[key]?.firstIndex(where: { $0.id == id }) else { return }
        waiting[key]!.remove(at: index).resume.resume(throwing: error)
    }

    private func release(_ key: String) {
        if var queue = waiting[key], !queue.isEmpty {
            let first = queue.removeFirst()
            waiting[key] = queue
            first.resume.resume()
        } else {
            waiting[key] = nil
            held.remove(key)
        }
    }
}

func withDeadline<T: Sendable>(
    _ seconds: Double, _ error: any Error & Sendable, _ job: @Sendable () async throws -> T
) async throws -> T {
    try await withoutActuallyEscaping(job) { job in
        try await withThrowingTaskGroup(of: T.self) { (group) async throws -> T in
            group.addTask { try await job() }
            group.addTask {
                try await Task.sleep(for: .seconds(seconds))
                throw error
            }
            defer { group.cancelAll() }
            return try await group.next()!
        }
    }
}

/// What the library reports, for metrics and traces. Never a token or a secret.
public struct ZitadelEvent: Sendable {
    public let name: String
    public let attributes: [String: String]
    public init(_ name: String, _ attributes: [String: String] = [:]) {
        self.name = name
        self.attributes = attributes
    }
}

/// The parts that the library takes from its surroundings.
public struct ZitadelServices: Sendable {
    public var http: any ZitadelHttpClient
    public var clock: any ZitadelClock
    public var random: any ZitadelRandom
    public var cache: any ZitadelCache
    public var locker: any ZitadelLocker
    public var timeout: TimeInterval
    public var observer: (@Sendable (ZitadelEvent) -> Void)?

    public init(
        http: (any ZitadelHttpClient)? = nil, clock: (any ZitadelClock)? = nil, random: (any ZitadelRandom)? = nil,
        cache: (any ZitadelCache)? = nil, locker: (any ZitadelLocker)? = nil, timeout: TimeInterval = 10,
        observer: (@Sendable (ZitadelEvent) -> Void)? = nil
    ) {
        let clock = clock ?? ZitadelSystemClock()
        self.http = http ?? ZitadelURLSessionClient()
        self.clock = clock
        self.random = random ?? ZitadelSystemRandom()
        self.cache = ZitadelCountedCache(cache ?? ZitadelMemoryCache(clock: clock), observer)
        self.locker = locker ?? ZitadelMemoryLocker()
        self.timeout = timeout
        self.observer = observer
    }

    func observe(_ name: String, _ attributes: [String: String] = [:]) {
        observer?(ZitadelEvent(name, attributes))
    }

    /// Reports a problem that does not stop the call, as the event `warn`.
    func warn(_ error: any Error) {
        let known = error as? ZitadelAuthError
        var attributes = ["code": known?.code.rawValue ?? "unknown"]
        attributes["field"] = known?.field
        observe("warn", attributes)
    }

    /// Sends a request with the timeout of the library.
    func send(_ request: ZitadelHttpRequest) async throws -> ZitadelHttpResponse {
        var request = request
        request.timeout = timeout
        return try await http.send(request)
    }

    var seconds: Int { Int(clock.now().timeIntervalSince1970.rounded(.down)) }
}

/// Reports lookups and repeated proofs. Only the kind in the key is read.
private struct ZitadelCountedCache: ZitadelCache {
    let inner: any ZitadelCache
    let observer: (@Sendable (ZitadelEvent) -> Void)?

    init(_ inner: any ZitadelCache, _ observer: (@Sendable (ZitadelEvent) -> Void)?) {
        self.inner = inner
        self.observer = observer
    }

    func get(_ key: String) async throws -> String? {
        let value = try await inner.get(key)
        let parts = key.split(separator: ":")
        if parts.count > 1, parts[0] == "zitadel" {
            observer?(ZitadelEvent("cache", ["kind": String(parts[1]), "result": value == nil ? "miss" : "hit"]))
        }
        return value
    }

    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws {
        try await inner.put(key, value, lifeSeconds: lifeSeconds)
    }

    func addIfAbsent(_ key: String, lifeSeconds: Int) async throws -> Bool {
        let added = try await inner.addIfAbsent(key, lifeSeconds: lifeSeconds)
        let parts = key.split(separator: ":")
        if parts.count > 2, parts[1] == "replay", !added {
            observer?(ZitadelEvent("repeated", ["kind": String(parts[2])]))
        }
        return added
    }
}
