import Foundation

/// Remembers proofs, so that each one works one time.
public struct ZitadelReplayGuard: Sendable {
    private let cache: any ZitadelCache

    public init(_ cache: any ZitadelCache) { self.cache = cache }

    /// Whether the value is new. It is then remembered for the time. A `quota` counts the value against an owner,
    /// and a new value of an owner that is at the limit is refused with `proofLimitReached`.
    public func first(_ kind: String, _ value: String, lifeSeconds: Int, quota: ZitadelQuota? = nil) async throws
        -> Bool
    {
        let key = "zitadel:replay:\(kind):\(sha256URL(value))"
        let life = max(lifeSeconds, 1)
        let hashed = quota.map {
            ZitadelQuota(owner: "zitadel:replay:owner:\(sha256URL($0.owner))", limit: $0.limit)
        }
        let outcome: ZitadelAddOutcome
        do {
            guard let hashed else { return try await cache.addIfAbsent(key, lifeSeconds: life) }
            outcome = try await cache.addWithinLimit(key, lifeSeconds: life, quota: hashed)
        } catch let error as ZitadelAuthError {
            throw error
        } catch {
            throw ZitadelAuthError(.storeUnavailable, cause: error)
        }
        switch outcome {
        case .added: return true
        case .present: return false
        case .overLimit: throw ZitadelAuthError(.proofLimitReached)
        }
    }
}
