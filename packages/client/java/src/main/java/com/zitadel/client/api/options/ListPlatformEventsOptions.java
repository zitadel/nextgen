package com.zitadel.client.api.options;

import java.util.List;
import java.util.Map;
import java.util.Set;
import java.time.OffsetDateTime;
import java.util.List;
import javax.annotation.Nullable;

/**
 * Options for the listPlatformEvents operation.
 */
public final class ListPlatformEventsOptions {
    @Nullable private List<String> category;
    @Nullable private List<String> eventType;
    @Nullable private String actorId;
    @Nullable private String userId;
    @Nullable private String clientId;
    @Nullable private String sessionId;
    @Nullable private String flowId;
    @Nullable private String correlationId;
    @Nullable private String requestId;
    @Nullable private String fingerprint;
    @Nullable private String entityType;
    @Nullable private String entityId;
    @Nullable private String teamId;
    @Nullable private List<String> operationId;
    @Nullable private List<String> statusClass;
    @Nullable private OffsetDateTime createdAfter;
    @Nullable private OffsetDateTime createdBefore;
    @Nullable private String order;
    @Nullable private String pageToken;
    @Nullable private Long limit;
    @Nullable private Integer timeout;
    @Nullable private Integer maxRetries;
    @Nullable private java.util.function.BiPredicate<com.zitadel.client.RetryInfo, Boolean> shouldRetry;
    @Nullable private Map<String, String> headers;
    @Nullable private String rawQuery;
    @Nullable private Map<String, Object> rawBody;
    @Nullable private List<String> omitHeaders;
    @Nullable private String requestUrl;

    /**
     * Creates an options instance with the required parameters.
     *
     */
    public ListPlatformEventsOptions() {
    }

    /**
     * Sets the {@code category} parameter.
     *
     * <p>Only events of this category. Repeat the parameter to match any of several categories.
     *
     * @param category Only events of this category. Repeat the parameter to match any of several categories.
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions category(List<String> category) {
        this.category = category == null ? null : java.util.List.copyOf(category);
        return this;
    }

    /**
     * Returns the {@code category} parameter.
     *
     * <p>Only events of this category. Repeat the parameter to match any of several categories.
     *
     * @return the {@code category} parameter, or {@code null} if unset
     */
    @Nullable
    public List<String> category() {
        return category;
    }

    /**
     * Sets the {@code eventType} parameter.
     *
     * <p>Only events with exactly this `event_type`. Repeat the parameter to match any of several types.
     *
     * @param eventType Only events with exactly this `event_type`. Repeat the parameter to match any of several types.
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions eventType(List<String> eventType) {
        this.eventType = eventType == null ? null : java.util.List.copyOf(eventType);
        return this;
    }

    /**
     * Returns the {@code eventType} parameter.
     *
     * <p>Only events with exactly this `event_type`. Repeat the parameter to match any of several types.
     *
     * @return the {@code eventType} parameter, or {@code null} if unset
     */
    @Nullable
    public List<String> eventType() {
        return eventType;
    }

    /**
     * Sets the {@code actorId} parameter.
     *
     * <p>Only events triggered by this actor ID.
     *
     * @param actorId Only events triggered by this actor ID.
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions actorId(String actorId) {
        this.actorId = actorId;
        return this;
    }

    /**
     * Returns the {@code actorId} parameter.
     *
     * <p>Only events triggered by this actor ID.
     *
     * @return the {@code actorId} parameter, or {@code null} if unset
     */
    @Nullable
    public String actorId() {
        return actorId;
    }

    /**
     * Sets the {@code userId} parameter.
     *
     * <p>Only events that concern this user ID, whoever triggered them: the user's sign-ins, sessions and credentials, and the changes made to the user. Events recorded by a server version before this filter existed are not matched; they leave the list as retention removes them.
     *
     * @param userId Only events that concern this user ID, whoever triggered them: the user's sign-ins, sessions and credentials, and the changes made to the user. Events recorded by a server version before this filter existed are not matched; they leave the list as retention removes them.
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions userId(String userId) {
        this.userId = userId;
        return this;
    }

    /**
     * Returns the {@code userId} parameter.
     *
     * <p>Only events that concern this user ID, whoever triggered them: the user's sign-ins, sessions and credentials, and the changes made to the user. Events recorded by a server version before this filter existed are not matched; they leave the list as retention removes them.
     *
     * @return the {@code userId} parameter, or {@code null} if unset
     */
    @Nullable
    public String userId() {
        return userId;
    }

    /**
     * Sets the {@code clientId} parameter.
     *
     * <p>Only events produced by this application or agent.
     *
     * @param clientId Only events produced by this application or agent.
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions clientId(String clientId) {
        this.clientId = clientId;
        return this;
    }

    /**
     * Returns the {@code clientId} parameter.
     *
     * <p>Only events produced by this application or agent.
     *
     * @return the {@code clientId} parameter, or {@code null} if unset
     */
    @Nullable
    public String clientId() {
        return clientId;
    }

    /**
     * Sets the {@code sessionId} parameter.
     *
     * <p>Only events of this session ID.
     *
     * @param sessionId Only events of this session ID.
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions sessionId(String sessionId) {
        this.sessionId = sessionId;
        return this;
    }

    /**
     * Returns the {@code sessionId} parameter.
     *
     * <p>Only events of this session ID.
     *
     * @return the {@code sessionId} parameter, or {@code null} if unset
     */
    @Nullable
    public String sessionId() {
        return sessionId;
    }

    /**
     * Sets the {@code flowId} parameter.
     *
     * <p>Only events of this login flow ID.
     *
     * @param flowId Only events of this login flow ID.
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions flowId(String flowId) {
        this.flowId = flowId;
        return this;
    }

    /**
     * Returns the {@code flowId} parameter.
     *
     * <p>Only events of this login flow ID.
     *
     * @return the {@code flowId} parameter, or {@code null} if unset
     */
    @Nullable
    public String flowId() {
        return flowId;
    }

    /**
     * Sets the {@code correlationId} parameter.
     *
     * <p>Only events of this chain: the requests that one sign-in, invitation or project claim took, whoever sent them. Read the ID from the `correlation_id` of an event in the chain. Events recorded by a server version before this filter existed are not matched; they leave the list as retention removes them.
     *
     * @param correlationId Only events of this chain: the requests that one sign-in, invitation or project claim took, whoever sent them. Read the ID from the `correlation_id` of an event in the chain. Events recorded by a server version before this filter existed are not matched; they leave the list as retention removes them.
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions correlationId(String correlationId) {
        this.correlationId = correlationId;
        return this;
    }

    /**
     * Returns the {@code correlationId} parameter.
     *
     * <p>Only events of this chain: the requests that one sign-in, invitation or project claim took, whoever sent them. Read the ID from the `correlation_id` of an event in the chain. Events recorded by a server version before this filter existed are not matched; they leave the list as retention removes them.
     *
     * @return the {@code correlationId} parameter, or {@code null} if unset
     */
    @Nullable
    public String correlationId() {
        return correlationId;
    }

    /**
     * Sets the {@code requestId} parameter.
     *
     * <p>Only events of this HTTP request ID.
     *
     * @param requestId Only events of this HTTP request ID.
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions requestId(String requestId) {
        this.requestId = requestId;
        return this;
    }

    /**
     * Returns the {@code requestId} parameter.
     *
     * <p>Only events of this HTTP request ID.
     *
     * @return the {@code requestId} parameter, or {@code null} if unset
     */
    @Nullable
    public String requestId() {
        return requestId;
    }

    /**
     * Sets the {@code fingerprint} parameter.
     *
     * <p>Only events with this device fingerprint ID.
     *
     * @param fingerprint Only events with this device fingerprint ID.
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions fingerprint(String fingerprint) {
        this.fingerprint = fingerprint;
        return this;
    }

    /**
     * Returns the {@code fingerprint} parameter.
     *
     * <p>Only events with this device fingerprint ID.
     *
     * @return the {@code fingerprint} parameter, or {@code null} if unset
     */
    @Nullable
    public String fingerprint() {
        return fingerprint;
    }

    /**
     * Sets the {@code entityType} parameter.
     *
     * <p>Only events that affected this type of resource, such as `user`.
     *
     * @param entityType Only events that affected this type of resource, such as `user`.
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions entityType(String entityType) {
        this.entityType = entityType;
        return this;
    }

    /**
     * Returns the {@code entityType} parameter.
     *
     * <p>Only events that affected this type of resource, such as `user`.
     *
     * @return the {@code entityType} parameter, or {@code null} if unset
     */
    @Nullable
    public String entityType() {
        return entityType;
    }

    /**
     * Sets the {@code entityId} parameter.
     *
     * <p>Only events that affected the resource with this ID.
     *
     * @param entityId Only events that affected the resource with this ID.
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions entityId(String entityId) {
        this.entityId = entityId;
        return this;
    }

    /**
     * Returns the {@code entityId} parameter.
     *
     * <p>Only events that affected the resource with this ID.
     *
     * @return the {@code entityId} parameter, or {@code null} if unset
     */
    @Nullable
    public String entityId() {
        return entityId;
    }

    /**
     * Sets the {@code teamId} parameter.
     *
     * <p>Only events emitted under this team, as stored on the event.
     *
     * @param teamId Only events emitted under this team, as stored on the event.
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions teamId(String teamId) {
        this.teamId = teamId;
        return this;
    }

    /**
     * Returns the {@code teamId} parameter.
     *
     * <p>Only events emitted under this team, as stored on the event.
     *
     * @return the {@code teamId} parameter, or {@code null} if unset
     */
    @Nullable
    public String teamId() {
        return teamId;
    }

    /**
     * Sets the {@code operationId} parameter.
     *
     * <p>Only `request.api` events of this API operation, the `payload.operation_id` they record, such as `createUser`. Repeat the parameter to match any of up to 10 operations. Requests recorded by a server version before this filter existed are not matched; they leave the list as retention removes them.
     *
     * @param operationId Only `request.api` events of this API operation, the `payload.operation_id` they record, such as `createUser`. Repeat the parameter to match any of up to 10 operations. Requests recorded by a server version before this filter existed are not matched; they leave the list as retention removes them.
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions operationId(List<String> operationId) {
        this.operationId = operationId == null ? null : java.util.List.copyOf(operationId);
        return this;
    }

    /**
     * Returns the {@code operationId} parameter.
     *
     * <p>Only `request.api` events of this API operation, the `payload.operation_id` they record, such as `createUser`. Repeat the parameter to match any of up to 10 operations. Requests recorded by a server version before this filter existed are not matched; they leave the list as retention removes them.
     *
     * @return the {@code operationId} parameter, or {@code null} if unset
     */
    @Nullable
    public List<String> operationId() {
        return operationId;
    }

    /**
     * Sets the {@code statusClass} parameter.
     *
     * <p>Only `request.api` events whose response status, the `payload.status` they record, is in this class: `4xx` is 400 to 499. Repeat the parameter to match any of several classes: `4xx` and `5xx` are the failed requests. Requests recorded by a server version before this filter existed are not matched; they leave the list as retention removes them.
     *
     * @param statusClass Only `request.api` events whose response status, the `payload.status` they record, is in this class: `4xx` is 400 to 499. Repeat the parameter to match any of several classes: `4xx` and `5xx` are the failed requests. Requests recorded by a server version before this filter existed are not matched; they leave the list as retention removes them.
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions statusClass(List<String> statusClass) {
        this.statusClass = statusClass == null ? null : java.util.List.copyOf(statusClass);
        return this;
    }

    /**
     * Returns the {@code statusClass} parameter.
     *
     * <p>Only `request.api` events whose response status, the `payload.status` they record, is in this class: `4xx` is 400 to 499. Repeat the parameter to match any of several classes: `4xx` and `5xx` are the failed requests. Requests recorded by a server version before this filter existed are not matched; they leave the list as retention removes them.
     *
     * @return the {@code statusClass} parameter, or {@code null} if unset
     */
    @Nullable
    public List<String> statusClass() {
        return statusClass;
    }

    /**
     * Sets the {@code createdAfter} parameter.
     *
     * <p>Inclusive lower bound on `created_at` (RFC 3339).
     *
     * @param createdAfter Inclusive lower bound on `created_at` (RFC 3339).
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions createdAfter(OffsetDateTime createdAfter) {
        this.createdAfter = createdAfter;
        return this;
    }

    /**
     * Returns the {@code createdAfter} parameter.
     *
     * <p>Inclusive lower bound on `created_at` (RFC 3339).
     *
     * @return the {@code createdAfter} parameter, or {@code null} if unset
     */
    @Nullable
    public OffsetDateTime createdAfter() {
        return createdAfter;
    }

    /**
     * Sets the {@code createdBefore} parameter.
     *
     * <p>Exclusive upper bound on `created_at` (RFC 3339).
     *
     * @param createdBefore Exclusive upper bound on `created_at` (RFC 3339).
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions createdBefore(OffsetDateTime createdBefore) {
        this.createdBefore = createdBefore;
        return this;
    }

    /**
     * Returns the {@code createdBefore} parameter.
     *
     * <p>Exclusive upper bound on `created_at` (RFC 3339).
     *
     * @return the {@code createdBefore} parameter, or {@code null} if unset
     */
    @Nullable
    public OffsetDateTime createdBefore() {
        return createdBefore;
    }

    /**
     * Sets the {@code order} parameter.
     *
     * <p>The sort direction, by `created_at` and then `id`. The default `desc` lists the newest event first; `asc` lists the oldest first.
     *
     * @param order The sort direction, by `created_at` and then `id`. The default `desc` lists the newest event first; `asc` lists the oldest first.
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions order(String order) {
        this.order = order;
        return this;
    }

    /**
     * Returns the {@code order} parameter.
     *
     * <p>The sort direction, by `created_at` and then `id`. The default `desc` lists the newest event first; `asc` lists the oldest first.
     *
     * @return the {@code order} parameter, or {@code null} if unset
     */
    @Nullable
    public String order() {
        return order;
    }

    /**
     * Sets the {@code pageToken} parameter.
     *
     * <p>Token for fetching the next page of results. Obtain this value from `next_page_token` in the previous response. Omit to start from the beginning. Its format is opaque and may change between releases.
     *
     * @param pageToken Token for fetching the next page of results. Obtain this value from `next_page_token` in the previous response. Omit to start from the beginning. Its format is opaque and may change between releases.
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions pageToken(String pageToken) {
        this.pageToken = pageToken;
        return this;
    }

    /**
     * Returns the {@code pageToken} parameter.
     *
     * <p>Token for fetching the next page of results. Obtain this value from `next_page_token` in the previous response. Omit to start from the beginning. Its format is opaque and may change between releases.
     *
     * @return the {@code pageToken} parameter, or {@code null} if unset
     */
    @Nullable
    public String pageToken() {
        return pageToken;
    }

    /**
     * Sets the {@code limit} parameter.
     *
     * <p>Maximum number of items to return.
     *
     * @param limit Maximum number of items to return.
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions limit(Long limit) {
        this.limit = limit;
        return this;
    }

    /**
     * Returns the {@code limit} parameter.
     *
     * <p>Maximum number of items to return.
     *
     * @return the {@code limit} parameter, or {@code null} if unset
     */
    @Nullable
    public Long limit() {
        return limit;
    }

    /**
     * Returns an independent copy of these options: the same value for every parameter, the same
     * timeout, retry count, headers, raw query, raw body, omitted headers, request URL and retry decision.
     * A paged list uses it to send each page with its own cursor.
     *
     * @return the copy
     */
    public ListPlatformEventsOptions copy() {
        ListPlatformEventsOptions copy = new ListPlatformEventsOptions();
        copy.category = this.category == null ? null : java.util.List.copyOf(this.category);
        copy.eventType = this.eventType == null ? null : java.util.List.copyOf(this.eventType);
        copy.actorId = this.actorId;
        copy.userId = this.userId;
        copy.clientId = this.clientId;
        copy.sessionId = this.sessionId;
        copy.flowId = this.flowId;
        copy.correlationId = this.correlationId;
        copy.requestId = this.requestId;
        copy.fingerprint = this.fingerprint;
        copy.entityType = this.entityType;
        copy.entityId = this.entityId;
        copy.teamId = this.teamId;
        copy.operationId = this.operationId == null ? null : java.util.List.copyOf(this.operationId);
        copy.statusClass = this.statusClass == null ? null : java.util.List.copyOf(this.statusClass);
        copy.createdAfter = this.createdAfter;
        copy.createdBefore = this.createdBefore;
        copy.order = this.order;
        copy.pageToken = this.pageToken;
        copy.limit = this.limit;
        copy.timeout = timeout;
        copy.maxRetries = maxRetries;
        copy.shouldRetry = shouldRetry;
        copy.headers = headers == null ? null : java.util.Map.copyOf(headers);
        copy.rawQuery = rawQuery;
        copy.rawBody = rawBody;
        copy.omitHeaders = omitHeaders == null ? null : List.copyOf(omitHeaders);
        copy.requestUrl = requestUrl;
        return copy;
    }

    /**
     * Sets the end-to-end timeout for this call only, in milliseconds. It replaces the
     * transport's timeout for this call.
     *
     * @param timeout the timeout in milliseconds (positive), or {@code null} to keep the
     *     transport's timeout
     * @return this options instance for chaining
     * @throws IllegalArgumentException if {@code timeout} is not positive
     */
    public ListPlatformEventsOptions timeout(@Nullable Integer timeout) {
        if (timeout != null && timeout <= 0) {
            throw new IllegalArgumentException(
                    "Invalid timeout: must be a positive number of milliseconds (got " + timeout + ")");
        }
        this.timeout = timeout;
        return this;
    }

    /**
     * Returns the per-call timeout in milliseconds.
     *
     * @return the timeout, or {@code null} to use the transport's timeout
     */
    @Nullable
    public Integer timeout() {
        return timeout;
    }

    /**
     * Sets the retry count for this call only. It replaces the transport's retry count
     * for this call.
     *
     * @param maxRetries the number of retries ({@code 0} disables retries), or {@code null}
     *     to keep the transport's retry count
     * @return this options instance for chaining
     * @throws IllegalArgumentException if {@code maxRetries} is negative
     */
    public ListPlatformEventsOptions maxRetries(@Nullable Integer maxRetries) {
        if (maxRetries != null && maxRetries < 0) {
            throw new IllegalArgumentException(
                    "Invalid maxRetries: must be a non-negative integer (got " + maxRetries + ")");
        }
        this.maxRetries = maxRetries;
        return this;
    }

    /**
     * Returns the per-call retry count.
     *
     * @return the retry count, or {@code null} to use the transport's retry count
     */
    @Nullable
    public Integer maxRetries() {
        return maxRetries;
    }

    /**
     * Decides for this call only whether a failed attempt is sent again. It is asked before each
     * retry that is still possible, with the attempt that failed and whether the SDK would retry it
     * by its own rule, and its answer decides: {@code false} stops, {@code true} retries. It is not
     * asked when no retry is left, when the body can be sent only once, when the timeout leaves no
     * time for the wait, or after a timeout or a 401. What it throws ends the call.
     *
     * @param shouldRetry the decision, or {@code null} for the SDK's own rule
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions shouldRetry(
            @Nullable java.util.function.BiPredicate<com.zitadel.client.RetryInfo, Boolean> shouldRetry) {
        this.shouldRetry = shouldRetry;
        return this;
    }

    /**
     * Returns the retry decision of this call.
     *
     * @return the decision, or {@code null} for the SDK's own rule
     */
    @Nullable
    public java.util.function.BiPredicate<com.zitadel.client.RetryInfo, Boolean> shouldRetry() {
        return shouldRetry;
    }

    /**
     * Sets extra request headers for this call only. They are sent after the default
     * headers and replace a default header of the same name; the authentication headers
     * are applied after them.
     *
     * @param headers the headers to send, or {@code null} for none
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions headers(@Nullable Map<String, String> headers) {
        this.headers = headers == null ? null : java.util.Map.copyOf(headers);
        return this;
    }

    /**
     * Returns the per-call request headers.
     *
     * @return the headers, or {@code null} when none were set
     */
    @Nullable
    public Map<String, String> headers() {
        return headers;
    }

    /**
     * Query text appended after the encoded query parameters exactly as written, for a parameter
     * the specification does not declare. It may hold only URL query characters and complete
     * percent-encodings.
     *
     * @param rawQuery the query text to append, or {@code null} (or empty) to append nothing
     * @return this options instance for chaining
     * @throws IllegalArgumentException if {@code rawQuery} holds a character that is not allowed
     *     in a URL query or an incomplete percent-encoding
     */
    public ListPlatformEventsOptions rawQuery(@Nullable String rawQuery) {
        if (rawQuery != null && !isRawQuery(rawQuery)) {
            throw new IllegalArgumentException(
                    "Invalid raw query: must hold only URL query characters and complete percent-encodings");
        }
        this.rawQuery = rawQuery;
        return this;
    }

    /**
     * Returns the per-call raw query.
     *
     * @return the raw query, or {@code null} when none was set
     */
    @Nullable
    public String rawQuery() {
        return rawQuery;
    }

    /**
     * Fields for the request body that the specification does not declare. They are merged into
     * the top level of a JSON object body after the documented properties, in the order of the map,
     * and a key with the name of a documented property replaces its value. An operation with no
     * request body sends the map as its whole body. A value of {@code null} is sent as JSON
     * {@code null}. A call whose request body is not a JSON object (a form, multipart, binary,
     * array or scalar body) is refused before anything is sent.
     *
     * @param rawBody the fields to send, or {@code null} (or empty) to send none
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions rawBody(@Nullable Map<String, Object> rawBody) {
        this.rawBody =
                rawBody == null
                        ? null
                        : java.util.Collections.unmodifiableMap(new java.util.LinkedHashMap<>(rawBody));
        return this;
    }

    /**
     * Returns the per-call raw body fields.
     *
     * @return a copy of the fields in their order, or {@code null} when none were set
     */
    @Nullable
    public Map<String, Object> rawBody() {
        return rawBody == null ? null : new java.util.LinkedHashMap<>(rawBody);
    }

    /**
     * Leaves default headers out of this call: it is sent as if neither the configuration nor the
     * transport options held a header of these names, in any case. A header the call sets itself, and
     * the credential of the client, are still sent. A name that no default header has does nothing.
     *
     * @param omitHeaders the names of the headers, or {@code null} for none
     * @return this options instance for chaining
     */
    public ListPlatformEventsOptions omitHeaders(@Nullable List<String> omitHeaders) {
        this.omitHeaders = omitHeaders == null ? null : List.copyOf(omitHeaders);
        return this;
    }

    /**
     * Returns the names of the default headers this call leaves out.
     *
     * @return the names, or {@code null} when none were set
     */
    @Nullable
    public List<String> omitHeaders() {
        return omitHeaders;
    }

    /**
     * Sends this call to an absolute {@code http} or {@code https} URL that the server returned, such
     * as a saved link or a delta link, and still returns the typed result of the operation. The URL
     * takes the place of the base URL, the path and the documented query, so the path and query
     * arguments of the call are not sent. The credential of the client is sent only when the URL has
     * the origin (scheme, host and port) of the base URL. On a {@code Pages} method the URL is the
     * first page.
     *
     * @param requestUrl the URL, or {@code null} to call the documented one
     * @return this options instance for chaining
     * @throws IllegalArgumentException if {@code requestUrl} is not an absolute {@code http} or
     *     {@code https} URL
     */
    public ListPlatformEventsOptions requestUrl(@Nullable String requestUrl) {
        if (requestUrl != null && !isAbsoluteHttpUrl(requestUrl)) {
            throw new IllegalArgumentException("requestUrl must be an absolute http or https URL");
        }
        this.requestUrl = requestUrl;
        return this;
    }

    /**
     * Returns the URL this call is sent to in place of the documented one.
     *
     * @return the URL, or {@code null} when none was set
     */
    @Nullable
    public String requestUrl() {
        return requestUrl;
    }

    private static boolean isAbsoluteHttpUrl(String value) {
        if (!value.startsWith("http://") && !value.startsWith("https://")) {
            return false;
        }
        try {
            return java.net.URI.create(value).getHost() != null;
        } catch (IllegalArgumentException unparsable) {
            return false;
        }
    }

    /* RFC 3986 query characters: ASCII letters, digits, -._~, !$&'()*+,;=, :@/? and a percent
     * sign followed by exactly two hex digits. */
    private static boolean isRawQuery(String value) {
        int i = 0;
        while (i < value.length()) {
            char c = value.charAt(i);
            if (c == '%') {
                if (i + 2 >= value.length()
                        || !isHexDigit(value.charAt(i + 1))
                        || !isHexDigit(value.charAt(i + 2))) {
                    return false;
                }
                i += 3;
            } else if ((c >= 'a' && c <= 'z')
                    || (c >= 'A' && c <= 'Z')
                    || (c >= '0' && c <= '9')
                    || "-._~!$&'()*+,;=:@/?".indexOf(c) >= 0) {
                i++;
            } else {
                return false;
            }
        }
        return true;
    }

    private static boolean isHexDigit(char c) {
        return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F');
    }
}
