package com.zitadel.client.api.options

import java.time.OffsetDateTime

/**
 * Options for the listPlatformEvents operation.
 */
class ListPlatformEventsOptions(
    /** Only events of this category. Repeat the parameter to match any of several categories. */
    val category: List<String>? = null,
    /** Only events with exactly this `event_type`. Repeat the parameter to match any of several types. */
    val eventType: List<String>? = null,
    /** Only events triggered by this actor ID. */
    val actorId: String? = null,
    /** Only events that concern this user ID, whoever triggered them: the user's sign-ins, sessions and credentials, and the changes made to the user. Events recorded by a server version before this filter existed are not matched; they leave the list as retention removes them. */
    val userId: String? = null,
    /** Only events produced by this application or agent. */
    val clientId: String? = null,
    /** Only events of this session ID. */
    val sessionId: String? = null,
    /** Only events of this login flow ID. */
    val flowId: String? = null,
    /** Only events of this chain: the requests that one sign-in, invitation or project claim took, whoever sent them. Read the ID from the `correlation_id` of an event in the chain. Events recorded by a server version before this filter existed are not matched; they leave the list as retention removes them. */
    val correlationId: String? = null,
    /** Only events of this HTTP request ID. */
    val requestId: String? = null,
    /** Only events with this device fingerprint ID. */
    val fingerprint: String? = null,
    /** Only events that affected this type of resource, such as `user`. */
    val entityType: String? = null,
    /** Only events that affected the resource with this ID. */
    val entityId: String? = null,
    /** Only events emitted under this team, as stored on the event. */
    val teamId: String? = null,
    /** Only `request.api` events of this API operation, the `payload.operation_id` they record, such as `createUser`. Repeat the parameter to match any of up to 10 operations. Requests recorded by a server version before this filter existed are not matched; they leave the list as retention removes them. */
    val operationId: List<String>? = null,
    /** Only `request.api` events whose response status, the `payload.status` they record, is in this class: `4xx` is 400 to 499. Repeat the parameter to match any of several classes: `4xx` and `5xx` are the failed requests. Requests recorded by a server version before this filter existed are not matched; they leave the list as retention removes them. */
    val statusClass: List<String>? = null,
    /** Inclusive lower bound on `created_at` (RFC 3339). */
    val createdAfter: OffsetDateTime? = null,
    /** Exclusive upper bound on `created_at` (RFC 3339). */
    val createdBefore: OffsetDateTime? = null,
    /** The sort direction, by `created_at` and then `id`. The default `desc` lists the newest event first; `asc` lists the oldest first. */
    val order: String? = null,
    /** Token for fetching the next page of results. Obtain this value from `next_page_token` in the previous response. Omit to start from the beginning. Its format is opaque and may change between releases. */
    val pageToken: String? = null,
    /** Maximum number of items to return. */
    val limit: Long? = null,
    /**
     * The end-to-end timeout of this call in milliseconds, in place of the client's
     * `TransportOptions.timeout`; null keeps the client's setting.
     */
    val timeout: Long? = null,
    /**
     * Headers sent with this call only; one replaces any header of the same name set
     * elsewhere. Null sends none.
     */
    val headers: Map<String, String>? = null,
    /**
     * How many times this call is sent again after a retryable failure, in place of the
     * client's `TransportOptions.maxRetries`; `0` disables retries and null keeps the
     * client's setting.
     */
    val maxRetries: Int? = null,
    /**
     * Query text appended after the encoded query parameters exactly as written, for a parameter
     * the specification does not declare. It may hold only URL query characters and complete
     * percent-encodings.
     */
    val rawQuery: String? = null,
    /**
     * A field the specification does not declare, sent in the JSON object body of this call: it is
     * merged into the top level after the documented properties, in the order of the map, and a key
     * named like a documented property replaces its value. An operation with no request body sends it
     * as the whole body; a body that is not a JSON object refuses the call.
     */
    val rawBody: Map<String, Any?>? = null,
    /**
     * The names of default headers to leave out of this call: it is sent as if neither the
     * configuration nor the transport options held a header of these names, in any case. A header the
     * call sets itself, and the credential of the client, are still sent. A name that no default header
     * has does nothing.
     */
    val omitHeaders: List<String>? = null,
    /**
     * An absolute `http` or `https` URL that the server returned, such as a saved link or a delta link,
     * to send this call to; the typed result of the operation is still returned. The URL takes the place
     * of the base URL, the path and the documented query, so the path and query arguments of the call are
     * not sent. The credential of the client is sent only when the URL has the origin (scheme, host and
     * port) of the base URL. On a `Pages` method the URL is the first page.
     */
    val requestUrl: String? = null,
    /**
     * Decides for this call only whether a failed attempt is sent again. It is asked before each
     * retry that is still possible, with the attempt that failed and whether the SDK would retry it
     * by its own rule, and its answer decides: `false` stops, `true` retries. It is not asked when no
     * retry is left, when the body can be sent only once, when the timeout leaves no time for the
     * wait, or after a timeout or a 401. What it throws ends the call. Null keeps the SDK's own rule.
     */
    val shouldRetry: ((com.zitadel.client.RetryInfo, Boolean) -> Boolean)? = null,
) {
    /**
     * Returns a copy of these options with the given values: every parameter, the timeout, the retry
     * count, the headers, the raw query, the raw body, the omitted headers, the request URL and the retry
     * decision keep the value they have here unless a new one is passed. A paged list uses it to send each
     * page with its own cursor and leaves the caller's options untouched.
     */
    internal fun copy(
        category: List<String>? = this.category,
        eventType: List<String>? = this.eventType,
        actorId: String? = this.actorId,
        userId: String? = this.userId,
        clientId: String? = this.clientId,
        sessionId: String? = this.sessionId,
        flowId: String? = this.flowId,
        correlationId: String? = this.correlationId,
        requestId: String? = this.requestId,
        fingerprint: String? = this.fingerprint,
        entityType: String? = this.entityType,
        entityId: String? = this.entityId,
        teamId: String? = this.teamId,
        operationId: List<String>? = this.operationId,
        statusClass: List<String>? = this.statusClass,
        createdAfter: OffsetDateTime? = this.createdAfter,
        createdBefore: OffsetDateTime? = this.createdBefore,
        order: String? = this.order,
        pageToken: String? = this.pageToken,
        limit: Long? = this.limit,
        timeout: Long? = this.timeout,
        headers: Map<String, String>? = this.headers,
        maxRetries: Int? = this.maxRetries,
        rawQuery: String? = this.rawQuery,
        rawBody: Map<String, Any?>? = this.rawBody,
        omitHeaders: List<String>? = this.omitHeaders,
        requestUrl: String? = this.requestUrl,
        shouldRetry: ((com.zitadel.client.RetryInfo, Boolean) -> Boolean)? = this.shouldRetry,
    ): ListPlatformEventsOptions =
        ListPlatformEventsOptions(
            category = category,
            eventType = eventType,
            actorId = actorId,
            userId = userId,
            clientId = clientId,
            sessionId = sessionId,
            flowId = flowId,
            correlationId = correlationId,
            requestId = requestId,
            fingerprint = fingerprint,
            entityType = entityType,
            entityId = entityId,
            teamId = teamId,
            operationId = operationId,
            statusClass = statusClass,
            createdAfter = createdAfter,
            createdBefore = createdBefore,
            order = order,
            pageToken = pageToken,
            limit = limit,
            timeout = timeout,
            headers = headers,
            maxRetries = maxRetries,
            rawQuery = rawQuery,
            rawBody = rawBody,
            omitHeaders = omitHeaders,
            requestUrl = requestUrl,
            shouldRetry = shouldRetry,
        )
}
