import Foundation

/// The signed-in person's own data, read from ZITADEL in the hosted mode. Each read fails
/// with `serverUnavailable` or `serverRefused`.
public struct ZitadelMe: Sendable {
    typealias Read = @Sendable (String, Bool, [(String, String)]) async throws -> ZitadelJSON
    private let read: Read

    init(_ read: @escaping Read) { self.read = read }

    public func profile(_ query: [(String, String)] = []) async throws -> ZitadelJSON {
        try await read("users/me", true, query)
    }
    public func userSchema(_ query: [(String, String)] = []) async throws -> ZitadelJSON {
        try await read("users/me/schema", true, query)
    }
    public func sessionDetails(_ query: [(String, String)] = []) async throws -> ZitadelJSON {
        try await read("sessions/me", true, query)
    }
    public func sessions(_ query: [(String, String)] = []) async throws -> ZitadelJSON {
        try await read("users/me/sessions", true, query)
    }
    public func passkeys(_ query: [(String, String)] = []) async throws -> ZitadelJSON {
        try await read("users/me/passkeys", true, query)
    }
    public func identityLinks(_ query: [(String, String)] = []) async throws -> ZitadelJSON {
        try await read("users/me/identity_links", true, query)
    }
    public func consents(_ query: [(String, String)] = []) async throws -> ZitadelJSON {
        try await read("users/me/consents", true, query)
    }
    public func passwordState(_ query: [(String, String)] = []) async throws -> ZitadelJSON {
        try await read("users/me/password", true, query)
    }
    public func accessTokens(_ query: [(String, String)] = []) async throws -> ZitadelJSON {
        try await read("users/me/personal_access_tokens", false, query)
    }
    public func teams(_ query: [(String, String)] = []) async throws -> ZitadelJSON {
        try await read("users/me/teams", true, query)
    }
}
