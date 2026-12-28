import Foundation

/// Options for the listPlatformEvents operation.
public struct ListPlatformEventsOptions: Sendable {
    /// Only events of this category. Repeat the parameter to match any of several categories.
    public let category: [String]?
    /// Only events with exactly this `event_type`. Repeat the parameter to match any of several types.
    public let eventType: [String]?
    /// Only events triggered by this actor ID.
    public let actorId: String?
    /// Only events that concern this user ID, whoever triggered them: the user's sign-ins, sessions and credentials, and the changes made to the user. Events recorded by a server version before this filter existed are not matched; they leave the list as retention removes them.
    public let userId: String?
    /// Only events produced by this application or agent.
    public let clientId: String?
    /// Only events of this session ID.
    public let sessionId: String?
    /// Only events of this login flow ID.
    public let flowId: String?
    /// Only events of this chain: the requests that one sign-in, invitation or project claim took, whoever sent them. Read the ID from the `correlation_id` of an event in the chain. Events recorded by a server version before this filter existed are not matched; they leave the list as retention removes them.
    public let correlationId: String?
    /// Only events of this HTTP request ID.
    public let requestId: String?
    /// Only events with this device fingerprint ID.
    public let fingerprint: String?
    /// Only events that affected this type of resource, such as `user`.
    public let entityType: String?
    /// Only events that affected the resource with this ID.
    public let entityId: String?
    /// Only events emitted under this team, as stored on the event.
    public let teamId: String?
    /// Only `request.api` events of this API operation, the `payload.operation_id` they record, such as `createUser`. Repeat the parameter to match any of up to 10 operations. Requests recorded by a server version before this filter existed are not matched; they leave the list as retention removes them.
    public let operationId: [String]?
    /// Only `request.api` events whose response status, the `payload.status` they record, is in this class: `4xx` is 400 to 499. Repeat the parameter to match any of several classes: `4xx` and `5xx` are the failed requests. Requests recorded by a server version before this filter existed are not matched; they leave the list as retention removes them.
    public let statusClass: [String]?
    /// Inclusive lower bound on `created_at` (RFC 3339).
    public let createdAfter: Date?
    /// Exclusive upper bound on `created_at` (RFC 3339).
    public let createdBefore: Date?
    /// The sort direction, by `created_at` and then `id`. The default `desc` lists the newest event first; `asc` lists the oldest first.
    public let order: String?
    /// Token for fetching the next page of results. Obtain this value from `next_page_token` in the previous response. Omit to start from the beginning. Its format is opaque and may change between releases.
    public let pageToken: String?
    /// Maximum number of items to return.
    public let limit: Int64?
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

    public init(category: [String]? = nil, eventType: [String]? = nil, actorId: String? = nil, userId: String? = nil, clientId: String? = nil, sessionId: String? = nil, flowId: String? = nil, correlationId: String? = nil, requestId: String? = nil, fingerprint: String? = nil, entityType: String? = nil, entityId: String? = nil, teamId: String? = nil, operationId: [String]? = nil, statusClass: [String]? = nil, createdAfter: Date? = nil, createdBefore: Date? = nil, order: String? = nil, pageToken: String? = nil, limit: Int64? = nil, timeout: Int? = nil, headers: [String: String]? = nil, maxRetries: Int? = nil, rawQuery: String? = nil, rawBody: [String: AnyCodable]? = nil, omitHeaders: [String]? = nil, requestUrl: String? = nil, shouldRetry: (@Sendable (_ retry: RetryInfo, _ byDefault: Bool) -> Bool)? = nil) {
        self.category = category
        self.eventType = eventType
        self.actorId = actorId
        self.userId = userId
        self.clientId = clientId
        self.sessionId = sessionId
        self.flowId = flowId
        self.correlationId = correlationId
        self.requestId = requestId
        self.fingerprint = fingerprint
        self.entityType = entityType
        self.entityId = entityId
        self.teamId = teamId
        self.operationId = operationId
        self.statusClass = statusClass
        self.createdAfter = createdAfter
        self.createdBefore = createdBefore
        self.order = order
        self.pageToken = pageToken
        self.limit = limit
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
    public func withCursor(_ cursor: String) -> ListPlatformEventsOptions {
        return ListPlatformEventsOptions(category: category, eventType: eventType, actorId: actorId, userId: userId, clientId: clientId, sessionId: sessionId, flowId: flowId, correlationId: correlationId, requestId: requestId, fingerprint: fingerprint, entityType: entityType, entityId: entityId, teamId: teamId, operationId: operationId, statusClass: statusClass, createdAfter: createdAfter, createdBefore: createdBefore, order: order, pageToken: cursor, limit: limit, timeout: timeout, headers: headers, maxRetries: maxRetries, rawQuery: rawQuery, rawBody: rawBody, omitHeaders: omitHeaders, shouldRetry: shouldRetry)
    }
}
