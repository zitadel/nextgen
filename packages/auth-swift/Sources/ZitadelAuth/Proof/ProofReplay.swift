import Foundation

/// Remembers proofs, so that each one works one time.
public struct ZitadelReplayGuard: Sendable {
    private let cache: any ZitadelCache

    public init(_ cache: any ZitadelCache) { self.cache = cache }

    public func first(_ kind: String, _ value: String, lifeSeconds: Int) async throws -> Bool {
        let key = "zitadel:replay:\(kind):\(sha256URL(value))"
        do {
            return try await cache.addIfAbsent(key, lifeSeconds: max(lifeSeconds, 1))
        } catch let error as ZitadelAuthError {
            throw error
        } catch {
            throw ZitadelAuthError(.storeUnavailable, cause: error)
        }
    }
}
