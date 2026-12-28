#nullable enable

namespace ZitadelClient.Api.Options;

/// <summary>
/// Options for the CreatePlatformUser operation.
/// </summary>
public sealed class CreatePlatformUserOptions
{
    /// <summary>Adds the new user to this team: creating the user also creates an active membership in it. Omit it to create a user with no memberships. Use the `id` that `createTeam` (`POST /teams`) returns or `queryTeams` (`POST /teams/query`) lists. The team must be active, or the request answers `400`.  This is team membership, not lifecycle ownership. It does not decide who may deprovision the user, and the created user stays self-owned unless `lifecycle_owner_team_id` names a team. The owning team is reported on reads as `metadata.lifecycle_owner_team_id`.  The team also scopes team-unique attributes for this create: an attribute the schema marks unique per team is checked against this team's members. </summary>
    public string? TeamId { get; init; }

    /// <summary>Makes this team the owner of the new user's lifecycle, and the user an active member of it. Omit it to create a self-owned user. Use the `id` that `createTeam` (`POST /teams`) returns or `queryTeams` (`POST /teams/query`) lists.  A team that owns a user's lifecycle decides when the account ends: deactivating the team deactivates the user and ends their memberships in every team. A self-owned user survives the teams they belong to.  The team must be active. With `team_id` as well, both name the same team, or the request answers `400`: a user is created into one team. The owner is set here only and no operation changes it afterwards. </summary>
    public string? LifecycleOwnerTeamId { get; init; }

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
