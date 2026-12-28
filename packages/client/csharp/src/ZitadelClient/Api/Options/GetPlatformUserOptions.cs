#nullable enable

namespace ZitadelClient.Api.Options;

/// <summary>
/// Options for the GetPlatformUser operation.
/// </summary>
public sealed class GetPlatformUserOptions
{
    /// <summary>Serves the user only when they hold an active membership in this team, and answers `404` otherwise. Use the `id` that `createTeam` (`POST /teams`) returns or `queryTeams` (`POST /teams/query`) lists.  This is team membership, not lifecycle ownership: it asks which team the user collaborates in, not which team may deprovision them. The owning team is reported separately as `metadata.lifecycle_owner_team_id`, and a user can belong to many teams while owning their own lifecycle.  Only active memberships match. A user who has been invited but has not accepted is not served.  It reads the user's memberships, so it takes the same permission as the `team_id` filter on `POST /users/query`: `team_membership.read` for a project secret, read on the whole project for a console session. Otherwise the answer is `403 user.permission_denied`. </summary>
    public string? TeamId { get; init; }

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
}
