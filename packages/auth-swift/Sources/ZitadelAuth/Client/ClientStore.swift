import Foundation

/// Keeps the sealed tokens of the MCP client.
public protocol ZitadelTokenStore: Sendable {
    func get(_ key: String) async throws -> String?
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws
    /// Returns the value and removes it in one step.
    func take(_ key: String) async throws -> String?
}

public actor ZitadelMemoryTokenStore: ZitadelTokenStore {
    private var entries: [String: (value: String, until: Date)] = [:]
    private let clock: any ZitadelClock

    public init(clock: any ZitadelClock = ZitadelSystemClock()) { self.clock = clock }

    public func get(_ key: String) -> String? {
        if let entry = entries[key], entry.until <= clock.now() { entries[key] = nil }
        return entries[key]?.value
    }

    public func put(_ key: String, _ value: String, lifeSeconds: Int) {
        entries[key] = (value, clock.now().addingTimeInterval(Double(lifeSeconds)))
    }

    public func take(_ key: String) -> String? {
        let value = get(key)
        entries[key] = nil
        return value
    }
}
