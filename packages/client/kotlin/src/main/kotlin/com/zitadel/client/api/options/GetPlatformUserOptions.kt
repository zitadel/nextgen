package com.zitadel.client.api.options

/**
 * Options for the getPlatformUser operation.
 */
class GetPlatformUserOptions(
    /** Serves the user only when they hold an active membership in this team, and answers `404` otherwise. Use the `id` that `createTeam` (`POST /teams`) returns or `queryTeams` (`POST /teams/query`) lists.  This is team membership, not lifecycle ownership: it asks which team the user collaborates in, not which team may deprovision them. The owning team is reported separately as `metadata.lifecycle_owner_team_id`, and a user can belong to many teams while owning their own lifecycle.  Only active memberships match. A user who has been invited but has not accepted is not served.  It reads the user's memberships, so it takes the same permission as the `team_id` filter on `POST /users/query`: `team_membership.read` for a project secret, read on the whole project for a console session. Otherwise the answer is `403 user.permission_denied`. */
    val teamId: String? = null,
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
)
