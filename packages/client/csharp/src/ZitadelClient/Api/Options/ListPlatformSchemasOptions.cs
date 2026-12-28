#nullable enable
using ZitadelClient.Models;

namespace ZitadelClient.Api.Options;

/// <summary>
/// Options for the ListPlatformSchemas operation.
/// </summary>
public sealed class ListPlatformSchemasOptions
{
    /// <summary>Maximum number of items to return.</summary>
    public long? Limit { get; init; }

    /// <summary>Token for fetching the next page of results. Obtain this value from `next_page_token` in the previous response. Omit to start from the beginning. Its format is opaque and may change between releases. </summary>
    public string? PageToken { get; init; }

    /// <summary>The type of object of the schema to filter by.</summary>
    public string? ObjectType { get; init; }

    /// <summary>Which revisions to return. Schemas are immutable and versioned by URL, so editing one creates a new revision that shares its `objectType`.  `all` (the default) returns every revision: the full history an export, an audit or a GitOps diff needs. `latest` returns the newest revision of each `objectType`, which is one entry per schema.  A schema stored without an `objectType` is a revision of nothing, and is returned by both.  A `page_token` is bound to the mode it was issued in and is rejected by the other. </summary>
    public string? Revisions { get; init; }

    /// <summary>The kind of schema to filter by, read from the stored document's `kind` property.  `schema-url` is not a kind: it discriminates the create request body, not a stored schema. A schema registered by URL is stored as whatever document the URL served, and declares its own kind.  A schema stored without its document being parsed has no kind that could be read, and is excluded from every filtered result. </summary>
    public string? Kind { get; init; }

    /// <summary>Extra fields to add onto each returned schema.</summary>
    public HashSet<SchemaExpand>? Expand { get; init; }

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
    internal ListPlatformSchemasOptions WithCursor(string? cursor, bool firstPage)
    {
        return new ListPlatformSchemasOptions
        {
            Limit = this.Limit,
            PageToken = cursor,
            ObjectType = this.ObjectType,
            Revisions = this.Revisions,
            Kind = this.Kind,
            Expand = this.Expand,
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
