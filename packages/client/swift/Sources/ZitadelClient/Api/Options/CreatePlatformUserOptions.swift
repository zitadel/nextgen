import Foundation

/// Options for the createPlatformUser operation.
public struct CreatePlatformUserOptions: Sendable {
    /// Adds the new user to this team: creating the user also creates an active membership in it. Omit it to create a user with no memberships. Use the `id` that `createTeam` (`POST /teams`) returns or `queryTeams` (`POST /teams/query`) lists. The team must be active, or the request answers `400`.  This is team membership, not lifecycle ownership. It does not decide who may deprovision the user, and the created user stays self-owned unless `lifecycle_owner_team_id` names a team. The owning team is reported on reads as `metadata.lifecycle_owner_team_id`.  The team also scopes team-unique attributes for this create: an attribute the schema marks unique per team is checked against this team's members.
    public let teamId: String?
    /// Makes this team the owner of the new user's lifecycle, and the user an active member of it. Omit it to create a self-owned user. Use the `id` that `createTeam` (`POST /teams`) returns or `queryTeams` (`POST /teams/query`) lists.  A team that owns a user's lifecycle decides when the account ends: deactivating the team deactivates the user and ends their memberships in every team. A self-owned user survives the teams they belong to.  The team must be active. With `team_id` as well, both name the same team, or the request answers `400`: a user is created into one team. The owner is set here only and no operation changes it afterwards.
    public let lifecycleOwnerTeamId: String?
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

    public init(teamId: String? = nil, lifecycleOwnerTeamId: String? = nil, timeout: Int? = nil, headers: [String: String]? = nil, maxRetries: Int? = nil, rawQuery: String? = nil, rawBody: [String: AnyCodable]? = nil, omitHeaders: [String]? = nil, requestUrl: String? = nil, shouldRetry: (@Sendable (_ retry: RetryInfo, _ byDefault: Bool) -> Bool)? = nil) {
        self.teamId = teamId
        self.lifecycleOwnerTeamId = lifecycleOwnerTeamId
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
