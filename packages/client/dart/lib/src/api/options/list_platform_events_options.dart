import 'dart:typed_data';

import '../../cancellation_token.dart';
import '../../object_serializer.dart';
import '../../retry_info.dart';

/// Options for the listPlatformEvents operation.
class ListPlatformEventsOptions {
  /// Only events of this category. Repeat the parameter to match any of several categories. 
  final List<String>? category;

  /// Only events with exactly this `event_type`. Repeat the parameter to match any of several types. 
  final List<String>? eventType;

  /// Only events triggered by this actor ID.
  final String? actorId;

  /// Only events that concern this user ID, whoever triggered them: the user's sign-ins, sessions and credentials, and the changes made to the user. Events recorded by a server version before this filter existed are not matched; they leave the list as retention removes them. 
  final String? userId;

  /// Only events produced by this application or agent.
  final String? clientId;

  /// Only events of this session ID.
  final String? sessionId;

  /// Only events of this login flow ID.
  final String? flowId;

  /// Only events of this chain: the requests that one sign-in, invitation or project claim took, whoever sent them. Read the ID from the `correlation_id` of an event in the chain. Events recorded by a server version before this filter existed are not matched; they leave the list as retention removes them. 
  final String? correlationId;

  /// Only events of this HTTP request ID.
  final String? requestId;

  /// Only events with this device fingerprint ID.
  final String? fingerprint;

  /// Only events that affected this type of resource, such as `user`.
  final String? entityType;

  /// Only events that affected the resource with this ID.
  final String? entityId;

  /// Only events emitted under this team, as stored on the event.
  final String? teamId;

  /// Only `request.api` events of this API operation, the `payload.operation_id` they record, such as `createUser`. Repeat the parameter to match any of up to 10 operations. Requests recorded by a server version before this filter existed are not matched; they leave the list as retention removes them. 
  final List<String>? operationId;

  /// Only `request.api` events whose response status, the `payload.status` they record, is in this class: `4xx` is 400 to 499. Repeat the parameter to match any of several classes: `4xx` and `5xx` are the failed requests. Requests recorded by a server version before this filter existed are not matched; they leave the list as retention removes them. 
  final List<String>? statusClass;

  /// Inclusive lower bound on `created_at` (RFC 3339).
  final DateTime? createdAfter;

  /// Exclusive upper bound on `created_at` (RFC 3339).
  final DateTime? createdBefore;

  /// The sort direction, by `created_at` and then `id`. The default `desc` lists the newest event first; `asc` lists the oldest first. 
  final String? order;

  /// Token for fetching the next page of results. Obtain this value from `next_page_token` in the previous response. Omit to start from the beginning. Its format is opaque and may change between releases. 
  final String? pageToken;

  /// Maximum number of items to return.
  final int? limit;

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

  const ListPlatformEventsOptions({
    this.category,
    this.eventType,
    this.actorId,
    this.userId,
    this.clientId,
    this.sessionId,
    this.flowId,
    this.correlationId,
    this.requestId,
    this.fingerprint,
    this.entityType,
    this.entityId,
    this.teamId,
    this.operationId,
    this.statusClass,
    this.createdAfter,
    this.createdBefore,
    this.order,
    this.pageToken,
    this.limit,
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

  /// Returns a copy of these options that continues the list at [cursor]: the
  /// same value for every other parameter and the same timeout, headers,
  /// omitted headers, retry count, retry decision, raw query, raw body and
  /// cancellation token. A paged list uses it to send each page with its own
  /// cursor. The `requestUrl` is not copied, because it names the first page only.
  ListPlatformEventsOptions withCursor(String cursor) => ListPlatformEventsOptions(
        category: category,
        eventType: eventType,
        actorId: actorId,
        userId: userId,
        clientId: clientId,
        sessionId: sessionId,
        flowId: flowId,
        correlationId: correlationId,
        requestId: requestId,
        fingerprint: fingerprint,
        entityType: entityType,
        entityId: entityId,
        teamId: teamId,
        operationId: operationId,
        statusClass: statusClass,
        createdAfter: createdAfter,
        createdBefore: createdBefore,
        order: order,
        pageToken: cursor,
        limit: limit,
        timeout: timeout,
        headers: headers,
        omitHeaders: omitHeaders,
        maxRetries: maxRetries,
        shouldRetry: shouldRetry,
        rawQuery: rawQuery,
        rawBody: rawBody,
        cancellationToken: cancellationToken,
      );
}
