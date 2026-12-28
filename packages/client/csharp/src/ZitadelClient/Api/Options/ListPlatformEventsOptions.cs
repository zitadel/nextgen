#nullable enable

namespace ZitadelClient.Api.Options;

/// <summary>
/// Options for the ListPlatformEvents operation.
/// </summary>
public sealed class ListPlatformEventsOptions
{
    /// <summary>Only events of this category. Repeat the parameter to match any of several categories. </summary>
    public List<string>? Category { get; init; }

    /// <summary>Only events with exactly this `event_type`. Repeat the parameter to match any of several types. </summary>
    public List<string>? EventType { get; init; }

    /// <summary>Only events triggered by this actor ID.</summary>
    public string? ActorId { get; init; }

    /// <summary>Only events that concern this user ID, whoever triggered them: the user's sign-ins, sessions and credentials, and the changes made to the user. Events recorded by a server version before this filter existed are not matched; they leave the list as retention removes them. </summary>
    public string? UserId { get; init; }

    /// <summary>Only events produced by this application or agent.</summary>
    public string? ClientId { get; init; }

    /// <summary>Only events of this session ID.</summary>
    public string? SessionId { get; init; }

    /// <summary>Only events of this login flow ID.</summary>
    public string? FlowId { get; init; }

    /// <summary>Only events of this chain: the requests that one sign-in, invitation or project claim took, whoever sent them. Read the ID from the `correlation_id` of an event in the chain. Events recorded by a server version before this filter existed are not matched; they leave the list as retention removes them. </summary>
    public string? CorrelationId { get; init; }

    /// <summary>Only events of this HTTP request ID.</summary>
    public string? RequestId { get; init; }

    /// <summary>Only events with this device fingerprint ID.</summary>
    public string? Fingerprint { get; init; }

    /// <summary>Only events that affected this type of resource, such as `user`.</summary>
    public string? EntityType { get; init; }

    /// <summary>Only events that affected the resource with this ID.</summary>
    public string? EntityId { get; init; }

    /// <summary>Only events emitted under this team, as stored on the event.</summary>
    public string? TeamId { get; init; }

    /// <summary>Only `request.api` events of this API operation, the `payload.operation_id` they record, such as `createUser`. Repeat the parameter to match any of up to 10 operations. Requests recorded by a server version before this filter existed are not matched; they leave the list as retention removes them. </summary>
    public List<string>? OperationId { get; init; }

    /// <summary>Only `request.api` events whose response status, the `payload.status` they record, is in this class: `4xx` is 400 to 499. Repeat the parameter to match any of several classes: `4xx` and `5xx` are the failed requests. Requests recorded by a server version before this filter existed are not matched; they leave the list as retention removes them. </summary>
    public List<string>? StatusClass { get; init; }

    /// <summary>Inclusive lower bound on `created_at` (RFC 3339).</summary>
    public DateTimeOffset? CreatedAfter { get; init; }

    /// <summary>Exclusive upper bound on `created_at` (RFC 3339).</summary>
    public DateTimeOffset? CreatedBefore { get; init; }

    /// <summary>The sort direction, by `created_at` and then `id`. The default `desc` lists the newest event first; `asc` lists the oldest first. </summary>
    public string? Order { get; init; }

    /// <summary>Token for fetching the next page of results. Obtain this value from `next_page_token` in the previous response. Omit to start from the beginning. Its format is opaque and may change between releases. </summary>
    public string? PageToken { get; init; }

    /// <summary>Maximum number of items to return.</summary>
    public long? Limit { get; init; }

    /// <summary>
    /// End-to-end timeout in milliseconds for this call only: it replaces
    /// <see cref="TransportOptions.Timeout"/> and must be greater than zero.
    /// When null the transport's timeout applies.
    /// </summary>
    public int? Timeout { get; init; }

    /// <summary>
    /// Extra request headers for this call only. They are sent after the
    /// default and authentication headers and replace a header of the same
    /// name, whatever its casing.
    /// </summary>
    public IReadOnlyDictionary<string, string>? Headers
    {
        get => _headers;
        init => _headers = value is null ? null : new Dictionary<string, string>(value);
    }

    private readonly IReadOnlyDictionary<string, string>? _headers;

    /// <summary>
    /// Default headers to leave out of this call: it is sent as if neither the configuration nor the
    /// transport options held a header of these names, in any case. A header the call sets itself, and
    /// the credential of the client, are still sent. A name that no default header has does nothing.
    /// </summary>
    public IReadOnlyList<string>? OmitHeaders
    {
        get => _omitHeaders;
        init => _omitHeaders = value is null ? null : [.. value];
    }

    private readonly IReadOnlyList<string>? _omitHeaders;

    /// <summary>
    /// Maximum number of retries for this call only: it replaces
    /// <see cref="TransportOptions.MaxRetries"/>, and 0 turns retries off.
    /// When null the transport's setting applies.
    /// </summary>
    public int? MaxRetries { get; init; }

    /// <summary>
    /// Decides for this call only whether a failed attempt is sent again. It is asked before each
    /// retry that is still possible, with the attempt that failed and whether the SDK would retry it
    /// by its own rule, and its answer decides: false stops, true retries. It is not asked when no
    /// retry is left, when the body can be sent only once, when the timeout leaves no time for the
    /// wait, or after a timeout or a 401. What it throws ends the call. When null the rule of the SDK applies.
    /// </summary>
    public Func<RetryInfo, bool, bool>? ShouldRetry { get; init; }

    /// <summary>
    /// Query text appended after the encoded query parameters exactly as written, for a
    /// parameter the specification does not declare. It may hold only URL query characters
    /// and complete percent-encodings.
    /// </summary>
    public string? RawQuery { get; init; }

    /// <summary>
    /// Extra fields for the JSON request body of this call only, for a field the specification
    /// does not declare. They are merged into the top level of a JSON object body after the
    /// documented properties, in the order of the map, and a key named like a documented
    /// property replaces its value. A call with no request body sends the map as its whole
    /// JSON body; an empty map adds nothing. A body that is not a JSON object is refused.
    /// </summary>
    public IReadOnlyDictionary<string, object?>? RawBody
    {
        get => _rawBody;
        init => _rawBody = value is null ? null : new Dictionary<string, object?>(value);
    }

    private readonly IReadOnlyDictionary<string, object?>? _rawBody;

    /// <summary>
    /// An absolute http or https URL that the server returned, such as a saved link or a delta link,
    /// to send this call to; the result is still the typed one of the operation. It takes the place of
    /// the base URL, the path and the documented query, so the path and query arguments of the call are
    /// not sent. The credential of the client is sent only when the URL has the origin (scheme, host and
    /// port) of the base URL. On a <c>...PagesAsync</c> method the URL is the first page. Any other text
    /// is refused with an <see cref="ArgumentException"/> before anything is sent.
    /// </summary>
    public string? RequestUrl { get; init; }

    /// <summary>
    /// Returns a copy of these options that starts at another cursor: the same value for every
    /// other parameter, the same timeout, retry count, headers, raw query, raw body, omitted headers and
    /// retry decision. A paged list uses it to send each page with its own cursor.
    /// </summary>
    /// <param name="cursor">The cursor of the copy.</param>
    /// <param name="firstPage">Whether the copy is of the first page, the only one the request URL names.</param>
    internal ListPlatformEventsOptions WithCursor(string? cursor, bool firstPage)
    {
        return new ListPlatformEventsOptions
        {
            Category = this.Category,
            EventType = this.EventType,
            ActorId = this.ActorId,
            UserId = this.UserId,
            ClientId = this.ClientId,
            SessionId = this.SessionId,
            FlowId = this.FlowId,
            CorrelationId = this.CorrelationId,
            RequestId = this.RequestId,
            Fingerprint = this.Fingerprint,
            EntityType = this.EntityType,
            EntityId = this.EntityId,
            TeamId = this.TeamId,
            OperationId = this.OperationId,
            StatusClass = this.StatusClass,
            CreatedAfter = this.CreatedAfter,
            CreatedBefore = this.CreatedBefore,
            Order = this.Order,
            PageToken = cursor,
            Limit = this.Limit,
            Timeout = this.Timeout,
            Headers = this.Headers,
            OmitHeaders = this.OmitHeaders,
            MaxRetries = this.MaxRetries,
            ShouldRetry = this.ShouldRetry,
            RawQuery = this.RawQuery,
            RawBody = this.RawBody,
            RequestUrl = firstPage ? this.RequestUrl : null,
        };
    }
}
