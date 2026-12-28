import Foundation

/// The response headers the revokePlatformSession operation declares, read in their
/// declared types. Build it from the headers of the raw result with
/// `RevokePlatformSessionResponseHeaders.from(result.headers)`.
public struct RevokePlatformSessionResponseHeaders: Sendable {
    /// Present only when the cookie revoked its own session: the session cookie, cleared (`Max-Age=0`).
    /// Example: __Host-zitadel_session=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax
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
    public static func from(_ headers: ResponseHeaders) throws -> RevokePlatformSessionResponseHeaders {
        return RevokePlatformSessionResponseHeaders(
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
