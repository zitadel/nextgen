import 'dart:typed_data';

import '../../cancellation_token.dart';
import '../../object_serializer.dart';
import '../../retry_info.dart';

/// Options for the createPlatformUser operation.
class CreatePlatformUserOptions {
  /// Adds the new user to this team: creating the user also creates an active membership in it. Omit it to create a user with no memberships. Use the `id` that `createTeam` (`POST /teams`) returns or `queryTeams` (`POST /teams/query`) lists. The team must be active, or the request answers `400`.  This is team membership, not lifecycle ownership. It does not decide who may deprovision the user, and the created user stays self-owned unless `lifecycle_owner_team_id` names a team. The owning team is reported on reads as `metadata.lifecycle_owner_team_id`.  The team also scopes team-unique attributes for this create: an attribute the schema marks unique per team is checked against this team's members. 
  final String? teamId;

  /// Makes this team the owner of the new user's lifecycle, and the user an active member of it. Omit it to create a self-owned user. Use the `id` that `createTeam` (`POST /teams`) returns or `queryTeams` (`POST /teams/query`) lists.  A team that owns a user's lifecycle decides when the account ends: deactivating the team deactivates the user and ends their memberships in every team. A self-owned user survives the teams they belong to.  The team must be active. With `team_id` as well, both name the same team, or the request answers `400`: a user is created into one team. The owner is set here only and no operation changes it afterwards. 
  final String? lifecycleOwnerTeamId;

  /// End-to-end timeout in milliseconds for this call only. When non-null it
  /// replaces the transport's timeout; null keeps it. Must not be negative.
  final int? timeout;

  /// Headers sent with this call only. A name that is already set, in any
  /// case, is replaced.
  final Map<String, String>? headers;

  /// Default headers to leave out of this call: it is sent as if neither the
  /// configuration nor the transport options held a header of these names, in
  /// any case. A header the call sets itself, and the credential of the client,
  /// are still sent. A name that no default header has does nothing.
  final List<String>? omitHeaders;

  /// How many times this call is sent again after a retryable failure,
  /// replacing the transport's `maxRetries`. 0 disables retries; null keeps
  /// the transport's value.
  final int? maxRetries;

  /// Decides for this call only whether a failed attempt is sent again. It is
  /// asked before each retry that is still possible, with the attempt that
  /// failed and whether the SDK would retry it by its own rule, and its answer
  /// decides: `false` stops, `true` retries. It is not asked when no retry is
  /// left, when the body can be sent only once, when the timeout leaves no time
  /// for the wait, or after a timeout or a 401. What it throws ends the call. Null keeps
  /// the SDK's own rule.
  final bool Function(RetryInfo retry, bool byDefault)? shouldRetry;

  /// Query text appended after the encoded query parameters exactly as written, for a parameter
  /// the specification does not declare. It may hold only URL query characters and complete
  /// percent-encodings.
  final String? rawQuery;

  /// Fields the specification does not declare, merged into the top level of a
  /// JSON object body after the documented properties, in the order of the map.
  /// A key named like a documented property replaces its value where it stands.
  /// An operation with no request body sends the map as its whole JSON body; an
  /// empty or null map adds nothing. A body that is not a JSON object is refused
  /// with an `ArgumentError`.
  final Map<String, Object?>? rawBody;

  /// An absolute http or https URL that the server returned, such as a saved
  /// link or a delta link, to send this call to; the result is still the typed
  /// one of the operation. It takes the place of the base URL, the path and the
  /// documented query, so the path and query arguments of the call are not
  /// sent. The credential of the client is sent only when the URL has the
  /// origin (scheme, host and port) of the base URL. On a `...Pages` method the
  /// URL is the first page. Any other text is refused with an `ArgumentError`
  /// before anything is sent.
  final String? requestUrl;

  /// Cancels this call: a token that is already cancelled sends nothing, and
  /// one cancelled while the call runs aborts its request (and the token
  /// request it started). Either way the call raises `CancelledException`
  /// (`The call was cancelled`). Merged with the client-level token of
  /// `TransportOptions`; null leaves only that one.
  final CancellationToken? cancellationToken;

  const CreatePlatformUserOptions({
    this.teamId,
    this.lifecycleOwnerTeamId,
    this.timeout,
    this.headers,
    this.omitHeaders,
    this.maxRetries,
    this.shouldRetry,
    this.rawQuery,
    this.rawBody,
    this.requestUrl,
    this.cancellationToken,
  });
}
