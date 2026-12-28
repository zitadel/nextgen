import 'dart:typed_data';

import '../../cancellation_token.dart';
import '../../object_serializer.dart';
import '../../retry_info.dart';

import '../../models/flow_definition_expand.dart';

/// Options for the listPlatformFlowDefinitions operation.
class ListPlatformFlowDefinitionsOptions {
  /// Maximum number of items to return.
  final int? limit;

  /// Token for fetching the next page of results. Obtain this value from `next_page_token` in the previous response. Omit to start from the beginning. Its format is opaque and may change between releases. 
  final String? pageToken;

  /// Only flow definitions with this purpose, for example `login`.
  final String? purpose;

  /// The flow name to filter by. Every revision of a flow shares its `name`, so the result is that flow's revisions, newest by creation time first. 
  final String? name;

  /// Which revisions to return. Every revision of a flow shares its `name`, so publishing a definition under an existing `name` adds a new revision.  `all` (the default) returns every revision: the full history an export, an audit or a GitOps diff needs. `latest` returns the newest revision of each `name`, which is one entry per flow.  A `page_token` is bound to the mode it was issued in and is rejected by the other. 
  final String? revisions;

  /// Related entities to embed on each returned flow definition.
  final List<FlowDefinitionExpand>? expand;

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

  const ListPlatformFlowDefinitionsOptions({
    this.limit,
    this.pageToken,
    this.purpose,
    this.name,
    this.revisions,
    this.expand,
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
  ListPlatformFlowDefinitionsOptions withCursor(String cursor) => ListPlatformFlowDefinitionsOptions(
        limit: limit,
        pageToken: cursor,
        purpose: purpose,
        name: name,
        revisions: revisions,
        expand: expand,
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
