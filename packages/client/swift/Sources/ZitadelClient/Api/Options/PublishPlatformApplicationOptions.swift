import Foundation

/// Options for the publishPlatformApplication operation.
public struct PublishPlatformApplicationOptions: Sendable {
    /// Optional. Send a key to retry the call safely, for example after its response was lost. A key is kept per project for 24 hours from the first request. A retry does not extend this time.  A retry with the same key and body writes no revision. It returns the first request's status, the application at its newest revision, and a new secret for each client the first request created. The secrets those clients held before stop working, including the ones the first response returned. A retry that replaces a secret fires the `application.client_secret.rotated` webhook.  Two bodies are the same when they hold the same JSON. Whitespace, the order of keys and the escaping of strings do not count. A field that is left out and the same field sent with its default value make two different bodies.  The same key with another body is refused with `app.idempotency_key_reused`. After 24 hours, the same key is handled like a new key. An empty key is handled like no key. Without a key, every call creates a revision.
    public let idempotencyKey: String?
    /// Per-call timeout in milliseconds, greater than zero. Replaces the
    /// transport's timeout for this call; nil keeps it.
    public let timeout: Int?
    /// Per-call request headers. Sent after the default and authentication
    /// headers and replacing a header of the same name, whatever its casing.
    public let headers: [String: String]?
    /// Per-call retry limit. Replaces the transport's `maxRetries` for this
    /// call; 0 turns retries off and nil keeps the transport's value.
    public let maxRetries: Int?
    /// Decides for this call only whether a failed attempt is sent again. It is
    /// asked before each retry that is still possible, with the attempt that
    /// failed and whether the SDK would retry it by its own rule, and its answer
    /// decides: `false` stops, `true` retries. It is not asked when no retry is
    /// left, when the body can be sent only once, when the timeout leaves no
    /// time for the wait, or after a timeout or a 401. Nil keeps the SDK's own rule.
    public let shouldRetry: (@Sendable (_ retry: RetryInfo, _ byDefault: Bool) -> Bool)?
    /// Query text appended after the encoded query parameters exactly as
    /// written, for a parameter the specification does not declare. It may hold
    /// only URL query characters and complete percent-encodings.
    public let rawQuery: String?
    /// Fields merged into the top level of a JSON object body after the
    /// documented properties, for a field the specification does not declare,
    /// added in key order. A key named like a documented property replaces its
    /// value. On an operation with no body the map is the whole JSON body.
    public let rawBody: [String: AnyCodable]?
    /// The names, in any case, of default headers to leave out of this call: it
    /// is sent as if neither the configuration nor the transport options held
    /// them. A header the call sets itself, and the credential of the client,
    /// are still sent. A name that no default header has does nothing.
    public let omitHeaders: [String]?
    /// An absolute http or https URL that the server returned, such as a saved
    /// link or a delta link, to send this call to. It takes the place of the base
    /// URL, the path and the documented query, so the path and query arguments of
    /// the call are not sent. The credential of the client is sent only when the
    /// URL has the origin (scheme, host and port) of the base URL. On a `Pages`
    /// method it is the first page. Any other text is refused with
    /// ``ConfigurationException/invalidRequest(_:)`` before anything is sent.
    public let requestUrl: String?

    public init(idempotencyKey: String? = nil, timeout: Int? = nil, headers: [String: String]? = nil, maxRetries: Int? = nil, rawQuery: String? = nil, rawBody: [String: AnyCodable]? = nil, omitHeaders: [String]? = nil, requestUrl: String? = nil, shouldRetry: (@Sendable (_ retry: RetryInfo, _ byDefault: Bool) -> Bool)? = nil) {
        self.idempotencyKey = idempotencyKey
        self.timeout = timeout
        self.headers = headers
        self.maxRetries = maxRetries
        self.shouldRetry = shouldRetry
        self.rawQuery = rawQuery
        self.rawBody = rawBody
        self.omitHeaders = omitHeaders
        self.requestUrl = requestUrl
    }
}
