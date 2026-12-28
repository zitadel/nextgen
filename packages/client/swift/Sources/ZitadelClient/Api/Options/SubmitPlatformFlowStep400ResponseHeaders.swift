import Foundation

/// The response headers the submitPlatformFlowStep operation declares, read in their
/// declared types. Build it from the headers of the raw result with
/// `SubmitPlatformFlowStep400ResponseHeaders.from(result.headers)`.
public struct SubmitPlatformFlowStep400ResponseHeaders: Sendable {
    /// The cookies this response sets, one `Set-Cookie` line per element; the
///     /// generated server emits the lines separately, since the comma-joined form
///     /// OpenAPI prescribes for array headers is invalid for `Set-Cookie`
///     /// (RFC 6265). Browsers never expose the header to script, so this shape
///     /// concerns server-side and generated non-browser clients only.
///     ///
///     /// The first element is always the flow's cookie, `_zflow_{id}` for the
///     /// response's `id`, holding the encrypted flow state: HttpOnly, Secure,
///     /// SameSite=Strict, Path=/. Starting a flow and every submit response that
///     /// returns a step rotate it, including validation failures; a submission
///     /// refused with an error sets no cookie. `GET /flows/{flow_id}` sets it only
///     /// when the render resolved a parked SSO identity. A response whose `id`
///     /// differs from the request's deletes the cookie under the old one. Starting
///     /// a flow deletes the oldest flow cookies the request carried, so a browser
///     /// holds at most three. The `sso-redirect` response appends the
///     /// browser-binding cookie the callback checks.
///     ///
    public let setCookie: [String]?
    /// Prevents browsers and shared caches from storing session-specific responses.
    /// Example: private, no-store
    public let cacheControl: String?

    private init(setCookie: [String]?, cacheControl: String?) {
        self.setCookie = setCookie
        self.cacheControl = cacheControl
    }

    /// Reads the declared headers from a raw response header map, matching
    /// each name whatever its casing. An absent header leaves its property nil. A
    /// `Set-Cookie` row is every line the response carried, never a joined value.
    ///
    /// - Parameter headers: The response headers, as `ApiResult.headers` gives them.
    /// - Returns: The declared headers in their declared types.
    /// - Throws: `SerializationException` when a header value does not parse as its
    ///   declared type.
    public static func from(_ headers: ResponseHeaders) throws -> SubmitPlatformFlowStep400ResponseHeaders {
        return SubmitPlatformFlowStep400ResponseHeaders(
            setCookie: headers.values(forName: "Set-Cookie").isEmpty ? nil : headers.values(forName: "Set-Cookie"),
            cacheControl: headers.value(forName: "Cache-Control")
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
