import Foundation

/// Keeps the sealed tokens of the MCP client.
public protocol ZitadelTokenStore: Sendable {
    func get(_ key: String) async throws -> String?
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws
    /// Returns the value and removes it in one step.
    func take(_ key: String) async throws -> String?
}

/// A token store in memory. It keeps at most 100 records per user and 100000 in total; when a limit is reached,
/// the oldest record is dropped.
public actor ZitadelMemoryTokenStore: ZitadelTokenStore {
    private static let maxEntries = 100_000
    private static let maxEntriesPerUser = 100

    private struct Entry {
        let value: String
        let until: Date
        let owner: String?
        let sequence: Int
    }

    private var entries: [String: Entry] = [:]
    private var order: [Int: String] = [:]
    private var byUser: [String: [String]] = [:]
    private var oldest = 0
    private var sequence = 0
    private let clock: any ZitadelClock

    public init(clock: any ZitadelClock = ZitadelSystemClock()) { self.clock = clock }

    public func get(_ key: String) -> String? {
        if let entry = entries[key], entry.until <= clock.now() { remove(key) }
        return entries[key]?.value
    }

    public func put(_ key: String, _ value: String, lifeSeconds: Int) {
        insert(nil, key, value, lifeSeconds: lifeSeconds)
    }

    public func take(_ key: String) -> String? {
        let value = get(key)
        remove(key)
        return value
    }

    func put(owner: String, _ key: String, _ value: String, lifeSeconds: Int) {
        insert(owner, key, value, lifeSeconds: lifeSeconds)
    }

    private func insert(_ owner: String?, _ key: String, _ value: String, lifeSeconds: Int) {
        remove(key)
        if let owner, let owned = byUser[owner], owned.count >= Self.maxEntriesPerUser { remove(owned[0]) }
        if entries.count >= Self.maxEntries {
            while order[oldest] == nil { oldest += 1 }
            if let victim = order[oldest] { remove(victim) }
        }
        sequence += 1
        entries[key] = Entry(
            value: value, until: clock.now().addingTimeInterval(Double(lifeSeconds)), owner: owner,
            sequence: sequence)
        order[sequence] = key
        if let owner { byUser[owner, default: []].append(key) }
    }

    private func remove(_ key: String) {
        guard let entry = entries.removeValue(forKey: key) else { return }
        order[entry.sequence] = nil
        guard let owner = entry.owner else { return }
        byUser[owner]?.removeAll { $0 == key }
        if byUser[owner]?.isEmpty == true { byUser[owner] = nil }
    }
}
