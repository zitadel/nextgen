import Foundation

/// The signing keys of a server. It loads them on first use, renews them after ten minutes
/// and for an unknown key ID, and asks at most one time in 30 seconds.
public actor ZitadelKeySet {
    private let url: String
    private let services: ZitadelServices
    private var cached: [ZitadelPublicKey] = []
    private var readAt: Date?
    private var fetchedAt = Date.distantPast
    private static let maxAge: TimeInterval = 86_400
    private var triedAt: Date?
    private var pending: Task<Void, any Error>?
    private var pendingId = 0
    /// The error of the last fetch, none after a success.
    private var failed: ZitadelAuthError?

    public init(url: String, services: ZitadelServices) {
        self.url = url
        self.services = services
    }

    /// Keeps the keys of an old address, as stale keys, until this one returns a usable set.
    func takeOver(_ old: ZitadelKeySet) async {
        let kept = await old.cached
        let at = await old.fetchedAt
        if cached.isEmpty {
            cached = kept
            fetchedAt = at
        }
    }

    public func keys(_ keyId: String? = nil) async throws -> [ZitadelPublicKey] {
        let now = services.clock.now()
        if !cached.isEmpty, now.timeIntervalSince(fetchedAt) >= Self.maxAge {
            cached = []
            readAt = nil
            if pending == nil { triedAt = nil }
        }
        let stale = readAt.map { now.timeIntervalSince($0) > 600 } ?? true
        let unknown = keyId != nil && !cached.contains { sameText($0.keyId?.value, keyId) }
        if stale || unknown, triedAt.map({ now.timeIntervalSince($0) > 30 }) ?? true {
            triedAt = now
            pendingId += 1
            let id = pendingId
            let reason = cached.isEmpty ? "start" : unknown ? "unknown_key" : "refresh"
            services.observe("keys.fetch", ["reason": reason])
            pending = Task {
                defer { self.finished(id) }
                try await self.read(now, keyId)
            }
        }
        if let pending, cached.isEmpty || unknown {
            try await pending.value
            // That load can have read a cache that does not have this key yet.
            if !cached.isEmpty, failed == nil, !has(keyId), triedAt == nil { return try await keys(keyId) }
        }
        // A refresh that only renews known keys never delays or fails a check.
        if cached.isEmpty { throw ZitadelAuthError(.serverUnavailable) }
        // The key can be a new one that the failed fetch would have brought.
        if let failed, !has(keyId) { throw failed }
        return cached
    }

    private func finished(_ id: Int) { if id == pendingId { pending = nil } }

    private func has(_ keyId: String?) -> Bool { keyId == nil || cached.contains { sameText($0.keyId?.value, keyId) } }

    private func read(_ now: Date, _ keyId: String?) async throws {
        let key = "zitadel:keys:\(url)"
        do {
            // Only the first load can come from the cache: later ones look for new keys.
            if cached.isEmpty, readAt == nil {
                let stored = (try? await services.cache.get(key)) ?? nil
                let at = stored.map { Self.fetched($0, now) } ?? now
                cached = now.timeIntervalSince(at) >= Self.maxAge ? [] : stored.map(Self.publicKeys) ?? []
                fetchedAt = at
                // A cache that does not have a new key yet must not hide it.
                if !cached.isEmpty, has(keyId) {
                    readAt = now
                    triedAt = nil
                    failed = nil
                    return
                }
            }
            let response = try await services.send(
                ZitadelHttpRequest(url: url, headers: ["accept": "application/json"]))
            guard response.ok, response.body.count <= 1_048_576 else { throw ZitadelReason("status") }
            let found = Self.publicKeys(response.text)
            if found.isEmpty { throw ZitadelReason("no usable signing key") }
            cached = found
            readAt = now
            fetchedAt = now
            failed = nil
            // A failing cache only costs another fetch.
            var stamped = try ZitadelJSON.parse(response.body).object ?? ZitadelJSONObject()
            stamped["fetched"] = ZitadelJSON(Int(now.timeIntervalSince1970))
            try? await services.cache.put(key, ZitadelJSON.object(stamped).text(), lifeSeconds: 86_400)
        } catch {
            let problem = ZitadelAuthError(.serverUnavailable, cause: error)
            failed = problem
            // Without any key the next request tries again.
            if cached.isEmpty { triedAt = nil }
            throw problem
        }
    }

    /// The time of the fetch of a cached set. A set without one is taken as new.
    private static func fetched(_ stored: String, _ now: Date) -> Date {
        let seconds = (try? ZitadelJSON.parse(stored))?["fetched"]?.int
        return seconds.map { Date(timeIntervalSince1970: TimeInterval($0)) } ?? now
    }

    /// The signing keys of a key set, without keys of an unknown kind.
    static func publicKeys(_ text: String) -> [ZitadelPublicKey] {
        guard let list = (try? ZitadelJSON.parse(text))?["keys"]?.array else { return [] }
        return list.compactMap { entry in
            // An entry that is no object must not disable the other keys.
            guard let jwk = entry.object else { return nil }
            var name = jwk["alg"].flatMap { $0 == .null ? nil : $0.string ?? "" }
            if name == nil {
                if jwk["kty"]?.string == "RSA" {
                    name = "RS256"
                } else {
                    name = ["P-256": "ES256", "P-384": "ES384", "Ed25519": "EdDSA"][jwk["crv"]?.string ?? ""]
                }
            }
            let verifies = jwk["key_ops"].map { $0.array?.contains { $0.string == "verify" } == true } ?? true
            guard let name, jwk["use"]?.string != "enc", verifies else { return nil }
            let kid = jwk["kid"]?.string.flatMap { try? ZitadelKeyId($0) }
            return ZitadelPublicKey(jwk: jwk, algorithm: name, keyId: kid)
        }
    }
}
