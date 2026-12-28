import Foundation

/// A secret text. It never appears in a description, a dump or a log line. Only `reveal()`
/// reads it.
public class ZitadelSecret: @unchecked Sendable, CustomStringConvertible, CustomDebugStringConvertible,
    CustomReflectable
{
    private let value: String

    public required init(_ value: String) throws {
        guard !value.isEmpty else { throw ZitadelAuthError.config("secret") }
        self.value = value
    }

    public class func from(_ value: String) throws -> Self { try self.init(value) }

    public func reveal() -> String { value }
    public var description: String { "[redacted]" }
    public var debugDescription: String { "[redacted]" }
    public var customMirror: Mirror { Mirror(self, children: []) }
}

public final class ZitadelAccessToken: ZitadelSecret, @unchecked Sendable {}
public final class ZitadelRefreshToken: ZitadelSecret, @unchecked Sendable {}
public final class ZitadelIdToken: ZitadelSecret, @unchecked Sendable {}
