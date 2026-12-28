import Foundation

/// The response headers the exchangePlatformHandoff operation declares, read in their
/// declared types. Build it from the headers of the raw result with
/// `ExchangePlatformHandoffResponseHeaders.from(result.headers)`.
public struct ExchangePlatformHandoffResponseHeaders: Sendable {
    /// The session cookie holding the token of the latest session:
///     /// `__Host-zitadel_session` with `Secure`, or `zitadel_session` without it over
///     /// plain http to a loopback host.
///     /// The server rotates it on every session exchange, and clients use it to authenticate API requests.
///     /// The server clears it when the session is revoked (sign-out).
///     ///
    /// Example: __Host-zitadel_session=<session-token>; HttpOnly; Secure; SameSite=Lax; Path=/; Max-Age=<ttl-seconds>
    public let setCookie: [String]?

    private init(setCookie: [String]?) {
        self.setCookie = setCookie
    }

    /// Reads the declared headers from a raw response header map, matching
    /// each name whatever its casing. An absent header leaves its property nil. A
    /// `Set-Cookie` row is every line the response carried, never a joined value.
    ///
    /// - Parameter headers: The response headers, as `ApiResult.headers` gives them.
    /// - Returns: The declared headers in their declared types.
    /// - Throws: `SerializationException` when a header value does not parse as its
    ///   declared type.
    public static func from(_ headers: ResponseHeaders) throws -> ExchangePlatformHandoffResponseHeaders {
        return ExchangePlatformHandoffResponseHeaders(
            setCookie: headers.values(forName: "Set-Cookie").isEmpty ? nil : headers.values(forName: "Set-Cookie")
        )
    }

    /// Every value of a list header, each split on commas, each item converted; nil when the header is absent.
    private static func typedList<T>(_ lines: [String], _ convert: (String) throws -> T) rethrows -> [T]? {
        guard !lines.isEmpty else { return nil }
        return try lines.flatMap(items).map(convert)
    }

    /// The comma-separated items of a header value, each one trimmed.
    private static func items(_ raw: String) -> [String] {
        return raw.split(separator: ",", omittingEmptySubsequences: false)
            .map { $0.trimmingCharacters(in: .whitespaces) }
    }

    /// Converts one header value, or throws the error that names the header.
    private static func parse<T>(
        _ raw: String, _ name: String, _ kind: String, _ convert: (String) -> T?
    ) throws -> T {
        guard let value = convert(raw) else {
            throw SerializationException(
                message: "Response header '\(name)' is not a valid \(kind): '\(raw)'")
        }
        return value
    }
}
