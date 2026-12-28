import Foundation

/// Options for the listMyProjects operation.
public struct ListMyProjectsOptions: Sendable {
    /// Maximum number of items to return.
    public let limit: Int64?
    /// Token for fetching the next page of results. Obtain this value from `next_page_token` in the previous response. Omit to start from the beginning. Its format is opaque and may change between releases.
    public let pageToken: String?
    /// Narrows the list to the projects whose name contains this text, ignoring case, as `contains` matches text in a query endpoint's filter. Send the same value with every `page_token` the search returns: a token continues the list it came from. An empty value lists every project, as leaving it out does.
    /// Example — Example: acme
    public let nameContains: String?
    /// Sorts the list by `created_at` and then `id`: `desc` lists the newest project first, `asc` the oldest first. Leave it out to list by project ID, which says nothing about when a project was created. Send the same value with every `page_token` the list returns: a token continues the list it came from, and under another order it is refused with `400`.
    /// Example — Example: desc
    public let order: SortDirection?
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

    public init(limit: Int64? = nil, pageToken: String? = nil, nameContains: String? = nil, order: SortDirection? = nil, timeout: Int? = nil, headers: [String: String]? = nil, maxRetries: Int? = nil, rawQuery: String? = nil, rawBody: [String: AnyCodable]? = nil, omitHeaders: [String]? = nil, requestUrl: String? = nil, shouldRetry: (@Sendable (_ retry: RetryInfo, _ byDefault: Bool) -> Bool)? = nil) {
        self.limit = limit
        self.pageToken = pageToken
        self.nameContains = nameContains
        self.order = order
        self.timeout = timeout
        self.headers = headers
        self.maxRetries = maxRetries
        self.shouldRetry = shouldRetry
        self.rawQuery = rawQuery
        self.rawBody = rawBody
        self.omitHeaders = omitHeaders
        self.requestUrl = requestUrl
    }

    /// Returns a copy of these options that continues the list at `cursor`: the
    /// same value for every other parameter and the same timeout, headers,
    /// retry count, raw query, raw body, omitted headers and retry decision. The copy has no `requestUrl`, because a
    /// cursor is sent to the documented URL. A paged list uses it to send each page with its own cursor.
    public func withCursor(_ cursor: String) -> ListMyProjectsOptions {
        return ListMyProjectsOptions(limit: limit, pageToken: cursor, nameContains: nameContains, order: order, timeout: timeout, headers: headers, maxRetries: maxRetries, rawQuery: rawQuery, rawBody: rawBody, omitHeaders: omitHeaders, shouldRetry: shouldRetry)
    }
}
