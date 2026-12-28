# Zitadel NextGen SDK

Auto-generated Dart SDK client for the Zitadel NextGen API.

## API information

- **License:** MIT (https://spdx.org/licenses/MIT.html)

## Requirements

- **Dart SDK:** `>=3.11.0 <4.0.0`

## Installation

Add the dependency to your `pubspec.yaml`:

```yaml
dependencies:
  zitadel_client: ^0.0.1
```

Then run `dart pub get`.

## Usage

```dart statements
import 'dart:io' as io;

import 'package:zitadel_client/zitadel_client.dart';

final host = io.Platform.environment['ZITADEL_NEXT_GEN_BASE_URL'];
if (host == null) {
  throw StateError('ZITADEL_NEXT_GEN_BASE_URL is not set');
}
final token = io.Platform.environment['ZITADEL_NEXT_GEN_TOKEN'];
if (token == null) {
  throw StateError('ZITADEL_NEXT_GEN_TOKEN is not set');
}
final client = Client.withToken(host: host, accessToken: token);
try {
  await client.system.getLive(null);
} finally {
  client.close();
}
```

Errors derive
from `OpenAPIException`; `NetworkException` and `NetworkTimeoutException` mean no
HTTP response arrived, and `TooManyRequestsException` is HTTP 429. See
`SKILLS.md` for authentication, servers and error handling.

### Raw responses

Every operation has a `...WithHttpInfo` variant returning an `ApiResult<T>`
with `statusCode`, `data`, `rawBody` and `headers`, a `ResponseHeaders`. It is the
way to read a response header.
An operation whose success response declares headers also has a
`<Operation>ResponseHeaders` type; `<Operation>ResponseHeaders.from(result.headers)`
reads them in their declared types. A 4xx, 5xx or default response that declares headers has its own `<Operation><Status>ResponseHeaders` type, where the status is the code (404), Client for 4XX, Server for 5XX or Default, read the same way from the error's response headers.

### Timeouts

`TransportOptions.builder().timeout(5000)` sets one end-to-end budget in milliseconds for the whole call: the connection, every redirect, every retry and the response body. A call that exceeds it fails with `NetworkTimeoutException`. The default is 60000 ms, and `null` waits indefinitely.

`TransportOptions.builder().maxResponseBytes(n)` bounds a buffered response body to `n` bytes (off by default): a body that passes it, on the wire or once decompressed, fails with `ResponseTooLargeException` and is never retried. A streamed response is not bounded by it.

### Automatic retries

`TransportOptions.builder().maxRetries(n)` sets how many times a failed call is
sent again; the default is 2 and `0` turns retries off. A call is retried after
a network error that happened before a response arrived (only for GET, HEAD, OPTIONS, TRACE, PUT, DELETE and QUERY; TLS and certificate failures are never retried), and after a response
with status 408, 409, 429 or 500-599 (not 501). The wait starts at 0.5 seconds,
doubles up to 8 seconds and carries up to 25% jitter; a `Retry-After` header
(seconds or an HTTP date, at most 60 seconds) replaces it. A `Retry-After-Ms` header (milliseconds, at most 60 seconds) is read before it, and an `X-Should-Retry` header of `true` or `false` overrides the status list for a status of 400 or more. Retries never extend
the request timeout: a wait that would outlast it is not taken and the last
error is reported. A call with a single-use `BodySource`, or a multipart body with a single-use file part, is never retried. Every retry
is a new request and asks the authenticator for its headers again.

```dart file
import 'package:zitadel_client/zitadel_client.dart';

TransportOptions newTransport() {
  return TransportOptions.builder().maxRetries(0).build();
}
```

`shouldRetry` in the per-call options decides for one call. It is given the failed attempt (a `RetryInfo`) and whether the SDK would send it again, and its answer replaces that decision: `false` stops, `true` retries a status or a dropped connection the SDK would not retry. It is asked only while a retry is still possible, so `maxRetries`, the timeout and a single-use body keep their limits, and it is not asked after a timeout or for a 401, which the credential renewal answers. An error it throws ends the call. An operation whose document turns retries off (`x-fern-retries` with `disabled: true`) is sent once, whatever the options say.

The `clock` argument of the client's constructor injects the clock the SDK reads time from and waits on: an implementation of `Clock` with `now()`, `elapsed()` and `sleep(duration)` (by default `SystemClock`). It supplies the time for token expiry, `Retry-After` dates and call deadlines, and the waits for retries and reconnects. A test passes a clock it moves forward itself, so nothing waits in real time. A call hook reads the same clock: `CallInfo.clock` is that clock, and `CallOutcome.duration` is measured on it. `TransportOptions.builder().jitter(false)` turns off the random jitter on retry waits, which is on by default, so each wait is exactly the computed delay.

### Idempotency key

Name an idempotency header in the transport options and the SDK adds one generated key to every call whose method is not GET, HEAD, OPTIONS or TRACE. The key is made once per call and every retry sends the same value. A key you send yourself, in the default or the per-call headers, is kept and repeated the same way. The option is `TransportOptions.builder().idempotencyHeader('Idempotency-Key')`, and it is off by default.

### Expired tokens

When an OAuth2 or OpenID Connect call is answered with 401, the cached access token is dropped (the refresh token is kept) and the request is sent once more with fresh headers. A second 401 is reported as `UnauthorizedException`. A single-use body, or a multipart body with a single-use file part, is not sent again. API key, basic and bearer authenticators never send a request again unless a challenge callback gives new credentials, and a call that carries its own `Authorization` header is never sent again.

### Saving and revoking a token

An OAuth2 or OpenID Connect authenticator keeps its token in memory. To use it again in a later process, save the token that `setTokenListener` hands you after every grant and refresh, and give it to `restoreToken` before the first call. `setTokenParams` adds parameters such as `audience` to every token request. `revokeToken` ends the token at the revocation URL of the server (RFC 7009) and forgets it, for a sign-out. The URL is the argument of the call, or else the one set with `setRevocationUrl`, which starts as the `x-revocation-url` of the security scheme; with neither, the call fails and nothing is sent. A refused revocation keeps the token, so the call can be repeated.

### Step-up authentication

An API can refuse a call and say what would make it succeed: `insufficient_user_authentication` asks the user to sign in again, with a stronger method or more recently (RFC 9470), and `insufficient_scope` asks for a token with more scopes (RFC 6750). Set a challenge callback on the authenticator to answer it. The callback is given the challenge of the `WWW-Authenticate` header, the description of the call and a client for the authorization server. When it returns an authenticator, the SDK sends the call once more with those credentials and keeps them for later calls. When it returns nothing, the caller gets the error of the API.

```dart file
import 'package:zitadel_client/zitadel_client.dart';

/// Your own sign-in: it sends the user to the authorization server and returns the new access token.
typedef SignIn = Future<String> Function(String? acrValues, int? maxAge, String? scope);

Client createStepUpClient(String host, String token, SignIn signIn) {
  final authenticator = BearerAuthenticator(host: host, token: token);
  authenticator.setChallengeCallback((challenge, call, authServer) async {
    final error = challenge.error;
    // Any other challenge keeps its error.
    if (error != 'insufficient_user_authentication' && error != 'insufficient_scope') {
      return null;
    }
    final newToken = await signIn(challenge.acrValues, challenge.maxAge, challenge.scope);
    return BearerAuthenticator(host: host, token: newToken);
  });
  return Client(authenticator: authenticator);
}
```

Calls that meet the same challenge at the same time wait for one run of the callback and share its answer, and the time it takes does not count against the timeout of the call. An error it raises reaches the caller. A call is sent again once at most, and never when its body can be sent only once or when it carries its own `Authorization` header. When the API later refuses the new credentials with 401 and the callback returns nothing, the authenticator goes back to its own. The callback must not use the client it answers for.

### Client-initiated backchannel authentication (CIBA)

With CIBA the user approves a sign-in on another device, such as a phone, while the call waits. The SDK has no authenticator for it, because an OpenAPI document cannot describe it, but a challenge callback is enough to build one. The callback below asks the authorization server to contact the user, then polls the token endpoint at the pace the server sets and returns the new token. Set it on the authenticator as in the section above. The client it is given posts forms over the transport of the SDK, with its proxy, TLS and timeout settings, sends each form once and raises the OAuth 2 server error for a refusal. The recipe waits through the call, so a test can replace the wait.

```dart file
import 'package:zitadel_client/zitadel_client.dart';

ChallengeCallback backchannelSignIn({
  required String host,
  required String backchannelUrl,
  required String tokenUrl,
  required String clientId,
  required String clientSecret,
  required String loginHint,
}) {
  return (challenge, call, authServer) async {
    // Any other challenge keeps its error.
    if (challenge.error != 'insufficient_user_authentication') {
      return null;
    }

    // Ask the authorization server to contact the user.
    final acrValues = challenge.acrValues;
    final request = {
      'client_id': clientId,
      'client_secret': clientSecret,
      'login_hint': loginHint,
      'scope': 'openid',
      'binding_message': 'Approve ${call.operationId}',
      if (acrValues != null) 'acr_values': acrValues,
    };
    final started = await authServer.postForm(backchannelUrl, request);

    // Poll the token endpoint until the user has answered.
    final poll = {
      'grant_type': 'urn:openid:params:grant-type:ciba',
      'auth_req_id': '${started['auth_req_id']}',
      'client_id': clientId,
      'client_secret': clientSecret,
    };
    final pace = started['interval'];
    var interval = pace is num ? pace.toInt() : 5;
    while (true) {
      await call.clock.sleep(Duration(seconds: interval));
      try {
        final token = await authServer.postForm(tokenUrl, poll);
        return BearerAuthenticator(host: host, token: '${token['access_token']}');
      } on OAuth2ServerException catch (refusal) {
        final code = refusal.code;
        if (code == 'slow_down') {
          // The server asks for five more seconds between two polls.
          interval += 5;
        } else if (code == 'expired_token') {
          // The user did not answer in time, so the caller gets the error of the API.
          return null;
        } else if (code != 'authorization_pending') {
          // Any other refusal, such as access_denied, reaches the caller.
          rethrow;
        }
      }
    }
  };
}
```

### Request id

The SDK sends no request id by default. `TransportOptions.builder().injectRequestId(true)` adds a unique `X-Request-ID` header to every request unless you set your own (header names are matched case-insensitively). Quote it when you report a problem with a call.

### Cancellation

Every operation's options take a `cancellationToken`. Cancelling the
`CancellationToken` aborts that call's request in flight (and the token request
it started) and raises `CancelledException` with the message
`The call was cancelled`. It is not an SDK API or network error and is never
retried, so it is distinct from the `NetworkTimeoutException` raised when the
request timeout elapses; a request that the `http.Client` aborts itself raises
it too, with `package:http`'s `RequestAbortedException` as its `cause`. A call
whose token is already cancelled sends nothing.
`TransportOptions.builder().cancellationToken(...)` sets a client-level token
that is merged with every call's token, so either one cancels the request; it
also covers a streamed body for as long as it is open, whose next read then
raises `CancelledException`.

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> getLiveCancelled(Client client) async {
  final cancellation = CancellationToken();
  final pending = client.system.getLive(
    GetLiveOptions(cancellationToken: cancellation),
  );
  cancellation.cancel();
  try {
    await pending;
  } on CancelledException {
    /* The call was cancelled: nothing more was sent or read. */
  }
}
```

### Streaming

An operation whose success response is binary (an octet stream, an image, `type: string, format: binary`) returns a `ByteStream` instead of the whole body in memory, so a large download never has to fit in memory. The call returns as soon as the response headers arrive, and the body is read as you consume it. A `ByteStream` has the status code, the headers and an idempotent `close()` that aborts the connection instead of draining it, so close it when you stop early (`try`/`finally`). `readAll()` reads the rest into memory and leaves the stream closed.

The call `timeout` covers the wait for the response headers and stops there. `idleTimeout` (in `TransportOptions`, default 60 seconds, `0` or `null` disables it) bounds the gap between two reads of the body and raises `NetworkTimeoutException`. Retries, redirects, token refresh and the error contract apply up to the headers exactly as for a buffered call; a request is never retried after the first body byte, and a non-2xx status raises the usual typed error with its body read up to 64 KiB and never returns a stream. A connection reset, or a body that ends before its declared `Content-Length`, raises `StreamException`, a `NetworkException` with status 0. `client.close()` cancels the streams that are still open, and their next read raises the closed-client error. A custom transport that does not implement `sendStreaming` fails a stream call with `UnsupportedError` naming it, and its buffered calls keep working.

An operation whose request body is raw binary (`type: string, format: binary`) takes a `BodySource` instead of buffering the bytes, so a large upload never has to fit in memory. A `BodySource` is replayable, made with `BodySource.of(bytes)`, `BodySource.ofFile(path)` or `BodySource.fromFactory(factory)` (a factory that opens a fresh stream each time), or single use, made with `BodySource.once(stream)`. The body is sent as it is read: a known length (bytes, a file, or a length you pass) goes out as `Content-Length` and an unknown length is sent chunked. A replayable body is read again for a retry after a 5xx, a 429 or a network error and for a 307 or 308 redirect. A single-use body is never retried, so the original error is raised unchanged, and a 307 or 308 is refused with `Refusing to replay a streamed request body`; it is never buffered to make a replay possible. The SDK never closes a stream you pass to `once` and closes the streams it opens itself from a file or a factory. It is replayed for a retry or a redirect only when every file part is replayable. A 401 that refreshes the token follows the same rule, and an event stream request with a single-use body is never reconnected. A multipart file part is a `BodySource` too, and it is streamed: the parts are sent in order and each file part is read from its source as the body is sent, never held whole in memory, with `Content-Length` when every part's length is known and chunked otherwise. A multipart body is sent again for a retry, a redirect or a token refresh only when every file part is replayable.

An operation whose success response is JSON Lines (`application/x-ndjson`, `application/jsonl`, `application/jsonlines`) or server-sent events (`text/event-stream`) has no buffered method. It has a `<operation>Stream` method that takes the operation's parameters, its options object and a trailing `StreamOptions`, and returns a `JsonLinesStream<T>` of the schema type or an `SseStream<T>` of `ServerSentEvent<T>` (`id`, `event`, `data`, `retry` and the raw `data` text; `T` is the schema of the `data`, or a string). Iterate it, and close it when you stop early. A JSON Lines line or JSON sequence record that does not decode or is `null`, and a line or event longer than `maxEventBytes` (1 MiB), raise `SerializationException` and end the stream. A JSON sequence record starts with the RS byte (0x1E) and may span lines; a body with no RS byte is an error naming record 1.

An event stream reconnects when the connection ends, fails or stays silent for the idle timeout: it asks again with fresh headers and `Last-Event-ID`, waits the server's `retry` value or `reconnectDelay` (1 second, doubling to 30 seconds with jitter), and raises the last failure after `maxReconnects` failures in a row without an event (5; 0 for a request with a body; `-1` is unlimited). It never reconnects after a 204, a status other than 408, 429 and 5xx, a response that is not `text/event-stream`, a cancellation or `client.close()`. An event named `error` raises `ApiException` with the response status and the data as its body, and a comment line such as a heartbeat counts as activity for the idle timeout. The generator option `sseTerminator` names a data value (such as `[DONE]`) that ends the stream and is not delivered. `StreamOptions` also takes `idleTimeout` and `lastEventId`.

### Pagination

An operation that returns a list one page at a time has a `<operation>Pages` method next to its plain method. It takes the same parameters in the same order and returns a `Paginator<T, C>`, where `T` is the item type and `C` is the type of the cursor parameter. The method sends no request: the first request goes out when you first read an item or a page, and each next request goes out only when you ask for more, so stopping early sends nothing further and leaves nothing to close. Read the items with `items()`, a `Stream<T>`, or the pages with `pages()`, a `Stream<Page<T, C>>` whose values have `items`, `nextCursor` and `result`, the same `ApiResult` that the `WithHttpInfo` variant returns, so the status and headers stay reachable. Reading again starts again from the starting position.

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> readEverything(Client client, String projectId, ListBrandingOptions? options) async {
  final list = client.branding.listBrandingPages(projectId, options);
  await for (final item in list.items()) {
    print(item);
  }
  await for (final page in list.pages()) {
    print('${page.items.length} items, status ${page.result.statusCode}');
  }
}
```

The cursor you pass to the method is the starting position, and the next cursor of a page resumes the list: pass it as the starting cursor of a new call. The page size and every other parameter, option and header are repeated unchanged on each page request, and each page is an ordinary call with its own retries, timeout, redirects, authentication and redaction. An error on a later page is raised from the read that needed it, after the items of the earlier pages were delivered, and ends the iteration; the SDK never skips a page. A list ends when the next cursor is absent, `null` or empty, and an empty page with a next cursor continues. A page that returns the cursor that was just sent raises `PaginationException`, a direct child of `OpenAPIException`, after its items were delivered, instead of looping. There is no total limit and no collect-all: use `Stream.take`.

How each style ends and resumes: an id list passes the `last_id` or `next_cursor` of each page as the starting cursor of the next request and ends when a declared `has_more` is false. An offset list starts at the offset you pass, sends the offset past the items it received on each next request, and ends on an empty page or when a declared `has_more` is false. A page-number list sends the page you pass, or none, and then asks for the page after each one, and ends on an empty page or when a declared `has_more` is false. A next URL list takes the URL in the body of each page, follows it only within the origin of the client, and ends when the property is absent, `null` or empty. A cursor, offset or page that does not advance raises `PaginationException` as a token cursor does.

A list that is followed by a `Link` header (`rel="next"`, RFC 8288) takes the next URL from the header of each response. A next URL that leaves the scheme, host or port of the client is refused with `PaginationException` and nothing, no credentials either, is sent to it; such a method has no starting cursor, so it cannot resume.

A list whose page body carries the next URL in a property (a next URL list) is followed in the same way as a `Link` list: the URL is taken from the body of each response, a next URL that leaves the scheme, host or port of the client is refused with `PaginationException`, nothing is sent to it, and such a method cannot resume from a saved position.

The generator finds a paged operation by its names and shape. The operation must be a GET with one JSON 2xx response, and it must match exactly one of these styles. A token cursor is one query parameter among `cursor`, `after`, `page_token`, `next_token`, `continuation_token` and `marker`, paired with a next-cursor property among `next_cursor`, `next_page_token`, `next_token`, `next_marker`, `next_continuation_token`, `continuation_token` and `next` of the same type. An id cursor is one query parameter among `starting_after`, `after_id` and `after`, paired with a boolean `has_more` and a string `last_id` or `next_cursor` property. A `Link` list has a `Link` header declared on the response. An offset list has an `offset` query parameter with a `limit`, and a page-number list has a `page` query parameter with one of `per_page`, `page_size`, `size` or `limit`. A next URL list has no cursor parameter and a string property with `format: uri` or `uri-reference`, or one named `next_url`, `next_uri`, `nextlink` or `next_link`, that is optional or nullable. An operation that matches more than one style is ambiguous, and one that is streamed is never paged; either keeps only its plain method, and the generation log names it and says why. The `x-fern-pagination` and `x-speakeasy-pagination` (cursor type) extensions are read as hints. The generator option `paginationOverrides` (a JSON object that maps an operation id to `none` or to `{style, requestParam, responseProperty, itemsProperty, hasMoreProperty}`, where the style is `token`, `link`, `id`, `offset`, `page` or `body`) wins over a hint and over inference, and `pagination=off` switches the feature off.

### Custom HTTP client

`TransportOptions.builder().httpClient(client)` makes the SDK send every
request through your own `package:http` `Client`. The SDK keeps its request
timeout, redirect handling, user agent and default headers on top, and never
closes the client: you own its lifecycle. Because the client carries its own
proxy and TLS settings, combining it with `proxy`, `caCertPath` or
`verifySsl(false)` is rejected when the options are built.

### Testing your code

Every API group has an interface (`ApplicationsApiInterface`) and the client has one (`ClientInterface`), so a test can replace the SDK with a hand-written fake: no mocking library, no network.

```dart file
import 'package:zitadel_client/zitadel_client.dart';

// Code under test takes the group interface, never the generated class.
void use(ApplicationsApiInterface api) {}

// A fake implements the interface; noSuchMethod keeps the operations you do not fake out of the way.
class Fake implements ApplicationsApiInterface {
  @override
  dynamic noSuchMethod(Invocation invocation) => throw UnimplementedError();
}

void main() {
  use(Fake());
}
```

A new operation in the API adds a method to the interface, so a fake that implements the whole interface stops compiling after you regenerate; forward `noSuchMethod` as above so only the operation you fake is written.

### Per-call options

Every operation takes an options object as its trailing argument (`null` when
you set nothing), also an operation with no parameters of its own. It carries
nine fields for that call only: `timeout` (end-to-end, in milliseconds,
replacing the transport's), `headers` (a header already set, in any case, is
replaced), `maxRetries` (replacing the transport's; `0` turns retries off),
`shouldRetry` (see Automatic retries),
`rawQuery`, `rawBody` (see Undocumented fields and endpoints),
`omitHeaders`, `requestUrl` (see Request controls) and
`cancellationToken` (see Cancellation). A negative `timeout` or
`maxRetries` is refused with an `ArgumentError`. `rawQuery` appends query text after the encoded query
parameters exactly as written, for a parameter the specification does not
declare; it may hold only URL query characters and complete percent-encodings,
and anything else is refused before the request is sent.

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> getLiveWithinTwoSeconds(Client client) async {
  await client.system.getLive(
    const GetLiveOptions(
      timeout: 2000,
      headers: {'X-Trace': 'abc'},
      maxRetries: 0,
    ),
  );
}
```

### Undocumented fields and endpoints

Send a field the document does not declare with `rawBody` in the per-call options: it is merged into the top level of a JSON object body after the documented properties, and a key with the name of a documented property replaces its value. Send a request to an endpoint the document does not describe with `request` on the client: it goes through the same authentication, retries, hooks, timeout and errors as a documented call and returns the status, headers, raw body and decoded JSON of the response. An absolute URL gets the credential of the client only when its scheme, host and port are those of the base URL; `credentialOrigins` allows other origins for one call.

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<void> getLiveWithAnExtraField(Client client) async {
  await client.system.getLive(
    const GetLiveOptions(
      rawBody: {'x_source': 'import-job'},
    ),
  );
}
```

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Future<Object?> fetchStatus(Client client) async {
  final result = await client.request(
    'GET',
    '/status',
    query: {'verbose': true},
    options: const RequestOptions(timeout: 2000),
  );
  return result.data;
}
```

### Request controls

- **Leave out a default header.** `omitHeaders: ['X-Team']` in the per-call options sends one call as if neither the configuration nor the transport options held a default header of that name, in any case. A header you set on the call itself, and the credential, are still sent.
- **Call a URL the server returned.** `requestUrl: url` in the per-call options runs an operation against an absolute `http` or `https` URL, such as a saved link or a delta link, and still returns its typed result. The URL takes the place of the base URL, the path and the documented query, so the path and query arguments of that call are not sent. The credential is sent only to the origin (scheme, host and port) of the base URL; your default headers are sent wherever the call goes. On a `...Pages` method the URL is the first page.
- **Build a request without sending it.** Every operation has an `...AsRequest` variant that returns a `BuiltRequest` with `method`, `url`, `headers` and `body`, for a batch or a sender of your own. It holds the credential, so do not log its headers. Nothing is sent, and the call hook is not called.
- **Read any response as a stream.** Every operation that returns a decoded body has a `...WithStreamingResponse` variant that returns a `ByteStream` as soon as the headers arrive, with the body unread and undecoded. Close it when you are done.
- **Name an uploaded file.** `BodySource.ofFile('scan.pdf').withFilename('invoice.pdf').withContentType('application/pdf')` sets the filename and the media type of a multipart file part. Without them the part is sent under the name of its field.
- **Number the attempts.** `TransportOptions.builder().attemptHeader('X-Attempt-Number')` sends the number of the attempt on every send, `1` for the first, so a server can tell a retry from a first attempt. It is off by default.
- **Compress request bodies.** `TransportOptions.builder().compressRequests(true)` sends JSON, form and text bodies gzipped. Streamed and multipart bodies are sent as they are, and a body that a server refuses with 415 is sent once more uncompressed. It is off by default.

### Hooks and telemetry

Every operation calls one small, optional hook around the call: it can edit the request headers before the request is sent and observe the status or the error afterwards, and it does nothing when no hook is set. Set it once on the client or on the `Configuration`, and combine several with `chainCallHooks`, which starts them in the order given and finishes their observers in the reverse order.

```dart file
import 'package:zitadel_client/zitadel_client.dart';

class SourceHook implements CallHook {
  @override
  CallObserver? start(CallInfo info, Map<String, String> headers) {
    headers['X-Source'] = 'nightly-job';
    return null;
  }
}

final client = Client.withToken(
  host: 'https://api.example.com',
  accessToken: 'your-token',
  callHook: SourceHook(),
);
```

`start` runs once per call, however many sends the call takes, right after the trace context is injected, so `headers` is the final header set: authentication and default headers included, and any of them can be replaced. A header you set is on every send of the call, retries and the replay after a 401 included; the fresh authentication headers of a replay still replace a header of the same name. `start` returns a `CallObserver`, or `null` when it has nothing to observe, and `CallObserver.finish` is called exactly once when the call has ended, with a `CallOutcome`: the `statusCode` (0 when no response arrived), the lower-cased response `headers` (`null` when no response arrived) and the `error`, the very error the caller receives, and the `duration`, the time on the client's clock from the moment `start` returns to the moment the outcome is known, before `finish` runs, so the time `start` itself takes is not counted. `CallInfo` carries the `operationId` as written in the spec, the upper-case `method`, the `urlTemplate`, the `url` without its query string, the `serverAddress` and the `clock`, the clock the client was built with. An error thrown by `start` reaches the caller unchanged, nothing is sent and `finish` is not called; an error thrown by `finish` is swallowed. The hook runs above the transport, so it also fires with a `package:http` `Client` you supplied.

To record one span, one request count and one duration per call, give the SDK a hook built on the OpenTelemetry API. The SDK itself has no OpenTelemetry dependency and Dart cannot detect an optional package, so this is a recipe you copy into your project rather than a class the SDK ships. It names the span after the operation id with kind client, sets `http.request.method`, `url.template`, `server.address`, `http.response.status_code` (only when a response arrived) and `error.type` (the status code for a status of 400 or more, else `timeout`, `network_error`, `serialization_error`, `cancelled` or `_OTHER`), and writes the `traceparent` of the client span into the request itself. The `opentelemetry` package offers no histogram and its SDK counter records nothing, so the count and the duration go to the functions you pass as `onRequest` and `onDuration`; forward them to your metrics library.

The function at the end of the recipe passes it as the `callHook`, with your tracer provider and propagator.

```dart file
import 'package:opentelemetry/api.dart' as otel;
import 'package:zitadel_client/zitadel_client.dart';

/// Records one span for every call, and hands its count and its duration to
/// the functions you give it.
class OpenTelemetryCallHook implements CallHook {
  OpenTelemetryCallHook({
    this.tracerProvider,
    this.propagator,
    this.currentContext,
    this.onRequest,
    this.onDuration,
  });

  /// The provider the spans come from; the global provider when null.
  final otel.TracerProvider? tracerProvider;

  /// Writes the trace context into the request; the global one when null.
  final otel.TextMapPropagator<dynamic>? propagator;

  /// The context the span is a child of; the active context when null.
  final otel.Context Function()? currentContext;

  /// Called once per call with the attributes of its span.
  final void Function(List<otel.Attribute> attributes)? onRequest;

  /// Called once per call with its duration in seconds and the attributes of
  /// its span.
  final void Function(double seconds, List<otel.Attribute> attributes)?
      onDuration;

  @override
  CallObserver? start(CallInfo info, Map<String, String> headers) {
    final tracer = (tracerProvider ?? otel.globalTracerProvider)
        .getTracer('zitadel_client', version: sdkVersion);
    final parent = (currentContext ?? () => otel.Context.current)();
    final attributes = [
      otel.Attribute.fromString('http.request.method', info.method),
      otel.Attribute.fromString('url.template', info.urlTemplate),
      otel.Attribute.fromString('server.address', info.serverAddress),
    ];
    final span = tracer.startSpan(
      info.operationId,
      context: parent,
      kind: otel.SpanKind.client,
      attributes: attributes,
    );
    final carrier = <String, String>{};
    (propagator ?? otel.globalTextMapPropagator).inject(
      otel.contextWithSpan(parent, span),
      carrier,
      _HeaderSetter(),
    );
    carrier.forEach((name, value) {
      if (value.isNotEmpty) {
        headers[name] = value;
      }
    });
    return _SpanObserver(this, span, attributes);
  }
}

class _SpanObserver implements CallObserver {
  _SpanObserver(this._hook, this._span, this._attributes);

  final OpenTelemetryCallHook _hook;
  final otel.Span _span;
  final List<otel.Attribute> _attributes;

  @override
  void finish(CallOutcome outcome) {
    final attributes = [..._attributes];
    if (outcome.statusCode > 0) {
      attributes.add(otel.Attribute.fromInt(
          'http.response.status_code', outcome.statusCode));
    }
    final errorType = _errorType(outcome);
    if (errorType != null) {
      attributes.add(otel.Attribute.fromString('error.type', errorType));
      _span.setStatus(otel.StatusCode.error);
    }
    _span.setAttributes(attributes);
    _span.end();
    _hook.onRequest?.call(attributes);
    _hook.onDuration?.call(outcome.duration.inMicroseconds / 1e6, attributes);
  }

  static String? _errorType(CallOutcome outcome) {
    if (outcome.statusCode >= 400) {
      return '${outcome.statusCode}';
    }
    final error = outcome.error;
    if (error == null) {
      return null;
    }
    if (error is NetworkTimeoutException) {
      return 'timeout';
    }
    if (error is NetworkException) {
      return 'network_error';
    }
    if (error is SerializationException) {
      return 'serialization_error';
    }
    if (error is CancelledException) {
      return 'cancelled';
    }
    return '_OTHER';
  }
}

class _HeaderSetter implements otel.TextMapSetter<Map<String, String>> {
  @override
  void set(Map<String, String> carrier, String key, String value) {
    carrier[key] = value;
  }
}

Client tracedClient() => Client.withToken(
  host: 'https://api.example.com',
  accessToken: 'your-token',
  callHook: OpenTelemetryCallHook(
    tracerProvider: otel.globalTracerProvider,
    propagator: otel.W3CTraceContextPropagator(),
  ),
);
```

#### Retry notifications

The observer a hook returns can also take a retry notification. It is called before each wait with the number of the attempt that failed, the wait, the status code (0 when no response arrived) and the error. The number of attempts of a call is one more than the number of notifications. In Dart it is the method `retry(info)` of `RetryObserver`, a `CallObserver` your observer implements instead; `info` is a `RetryInfo` with `attempt`, `delay`, `statusCode` and `error`.

### Operation metadata

Every operation carries what the specification says about it: the operation id, the HTTP method, the path template, the tags, the summary, the deprecated flag, the security requirements (the schemes and scopes of each alternative) and the vendor extensions (`x-...`), each value as JSON text.

- **Call hook.** The call information that a hook is told holds these values: `operationId`, `method`, `urlTemplate`, `tags`, `summary`, `deprecated`, `security` and `extensions`.
- **Documentation.** The documentation comment of every operation method shows its tags, deprecation, security and extensions.
- **Annotation.** Dart cannot carry an annotation on a method, so the metadata is in the call information and the documentation only.

To refuse the calls of operations with a tag such as `unsafe`, add a hook that throws when the call starts. Nothing is sent, and the caller receives the error.

```dart file
import 'package:zitadel_client/zitadel_client.dart';

class RefuseUnsafeHook implements CallHook {
  @override
  CallObserver? start(CallInfo info, Map<String, String> headers) {
    if (info.tags.contains('unsafe')) {
      throw StateError('${info.operationId} is tagged unsafe');
    }
    return null;
  }
}

Client refusingClient() => Client.withToken(
  host: 'https://api.example.com',
  accessToken: 'your-token',
  callHook: RefuseUnsafeHook(),
);
```

### Operations and OAuth scopes

Each operation is listed with the OAuth scopes its security requirement declares. An operation whose accepted schemes name no scope lists none, and sends the scopes the authenticator is configured with.

`REFERENCE.md` has an example of every operation.

| Operation | Method and path | OAuth scopes |
| --- | --- | --- |
| `getApplication` | `GET /projects/{project_id}/applications/{application_id}` | `application.read` of `oauth2` |
| `getApplicationRevision` | `GET /projects/{project_id}/applications/revisions/{revision_id}` | `application.read` of `oauth2` |
| `publishApplication` | `POST /projects/{project_id}/applications` | `application.write` of `oauth2` |
| `queryApplications` | `POST /projects/{project_id}/applications/query` | `application.read` of `oauth2` |
| `rotateApplicationClientSecret` | `POST /projects/{project_id}/applications/{application_id}/client_secret/rotate` | `application.write` of `oauth2` |
| `createAuthAttempt` | `POST /projects/{project_id}/auth_attempts` | `auth_attempt.write` of `oauth2` |
| `createAuthAttemptChallenge` | `POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges` | `auth_attempt.write` of `oauth2` |
| `createAuthAttemptHandoff` | `POST /projects/{project_id}/auth_attempts/{attempt_id}/handoff` | `auth_attempt.write` of `oauth2` |
| `getAuthAttempt` | `GET /projects/{project_id}/auth_attempts/{attempt_id}` | `auth_attempt.read` of `oauth2` |
| `verifyAuthAttemptChallenge` | `POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify` | `auth_attempt.write` of `oauth2` |
| `getBranding` | `GET /projects/{project_id}/branding/{branding_id}` | `branding.read` of `oauth2` |
| `listBranding` | `GET /projects/{project_id}/branding` | `branding.read` of `oauth2` |
| `publishBranding` | `POST /projects/{project_id}/branding` | `branding.write` of `oauth2` |
| `getConnection` | `GET /projects/{project_id}/connections/{connection_id}` | `connection.read` of `oauth2` |
| `getConnectionRevision` | `GET /projects/{project_id}/connections/revisions/{revision_id}` | `connection.read` of `oauth2` |
| `listConnectionRevisions` | `GET /projects/{project_id}/connections/{connection_id}/revisions` | `connection.read` of `oauth2` |
| `publishConnection` | `POST /projects/{project_id}/connections` | `connection.write` of `oauth2` |
| `queryConnections` | `POST /projects/{project_id}/connections/query` | `connection.read` of `oauth2` |
| `getDelegation` | `GET /projects/{project_id}/delegations/{delegation_id}` | `delegation.read` of `oauth2` |
| `queryDelegations` | `POST /projects/{project_id}/delegations/query` | `delegation.read` of `oauth2` |
| `revokeDelegation` | `POST /projects/{project_id}/delegations/{delegation_id}/revoke` | `delegation.delete` of `oauth2` |
| `createDeployment` | `POST /projects/{project_id}/deployments` | `deployment.write` of `oauth2` |
| `getDeployment` | `GET /projects/{project_id}/deployments/{deployment_id}` | `deployment.read` of `oauth2` |
| `listDeploymentVariables` | `GET /projects/{project_id}/deployments/{deployment_id}/variables` | `deployment.read`, `variable.read` of `oauth2` |
| `listDeployments` | `GET /projects/{project_id}/deployments` | `deployment.read` of `oauth2` |
| `rollbackDeployment` | `POST /projects/{project_id}/deployments/{deployment_id}/rollback` | `deployment.write` of `oauth2` |
| `getEvent` | `GET /projects/{project_id}/events/{event_id}` | `events.read` of `oauth2` |
| `listEvents` | `GET /projects/{project_id}/events` | `events.read` of `oauth2` |
| `getFlowDefinition` | `GET /projects/{project_id}/flow_definitions/{flow_definition_id}` | `flow_definition.read` of `oauth2` |
| `listFlowDefinitions` | `GET /projects/{project_id}/flow_definitions` | `flow_definition.read` of `oauth2` |
| `publishFlowDefinition` | `POST /projects/{project_id}/flow_definitions` | `flow_definition.write` of `oauth2` |
| `createFlow` | `POST /projects/{project_id}/flows` | none |
| `getFlowStep` | `GET /projects/{project_id}/flows/{flow_id}` | none |
| `submitFlowStep` | `POST /projects/{project_id}/flows/{flow_id}/submit` | none |
| `acceptInvitation` | `POST /platform/invitations/accept` | `role_assignment.create` of `oauth2` |
| `cancelInvitation` | `DELETE /projects/{project_id}/invitations/{invitation_id}` | `role_assignment.delete` of `oauth2` |
| `createInvitation` | `POST /projects/{project_id}/invitations` | `role_assignment.create` of `oauth2` |
| `getInvitation` | `GET /projects/{project_id}/invitations/{invitation_id}` | `role_assignment.read` of `oauth2` |
| `listInvitations` | `GET /projects/{project_id}/invitations` | `role_assignment.read` of `oauth2` |
| `lookupInvitation` | `POST /platform/invitations/lookup` | `role_assignment.read` of `oauth2` |
| `rejectInvitation` | `POST /platform/invitations/reject` | `role_assignment.create` of `oauth2` |
| `getOAuthSettings` | `GET /projects/{project_id}/oauth_settings/{oauth_settings_id}` | `oauth_settings.read` of `oauth2` |
| `addPlatformOrigin` | `POST /platform/origins` | `origin.write` of `oauth2` |
| `buildPlatformRelease` | `POST /platform/releases/build` | `release.write` of `oauth2` |
| `createPlatformAdmin` | `POST /platform/admins` | none |
| `createPlatformAuthAttempt` | `POST /platform/auth_attempts` | `auth_attempt.write` of `oauth2` |
| `createPlatformAuthAttemptChallenge` | `POST /platform/auth_attempts/{attempt_id}/challenges` | `auth_attempt.write` of `oauth2` |
| `createPlatformAuthAttemptHandoff` | `POST /platform/auth_attempts/{attempt_id}/handoff` | `auth_attempt.write` of `oauth2` |
| `createPlatformDeployment` | `POST /platform/deployments` | `deployment.write` of `oauth2` |
| `createPlatformFlow` | `POST /platform/flows` | none |
| `createPlatformRelease` | `POST /platform/releases` | `release.write` of `oauth2` |
| `deletePlatformAdmin` | `DELETE /platform/admins/{user_id}` | none |
| `deletePlatformVariable` | `DELETE /platform/variables/{variable_name}` | `variable.write` of `oauth2` |
| `evaluatePlatformPolicy` | `POST /platform/policies/evaluate` | `policy.read` of `oauth2` |
| `getPlatform` | `GET /platform` | `project.write` of `oauth2` |
| `getPlatformApplication` | `GET /platform/applications/{application_id}` | `application.read` of `oauth2` |
| `getPlatformApplicationRevision` | `GET /platform/applications/revisions/{revision_id}` | `application.read` of `oauth2` |
| `getPlatformAuthAttempt` | `GET /platform/auth_attempts/{attempt_id}` | `auth_attempt.read` of `oauth2` |
| `getPlatformBranding` | `GET /platform/branding/{branding_id}` | `branding.read` of `oauth2` |
| `getPlatformConnection` | `GET /platform/connections/{connection_id}` | `connection.read` of `oauth2` |
| `getPlatformConnectionRevision` | `GET /platform/connections/revisions/{revision_id}` | `connection.read` of `oauth2` |
| `getPlatformDelegation` | `GET /platform/delegations/{delegation_id}` | `delegation.read` of `oauth2` |
| `getPlatformDeployment` | `GET /platform/deployments/{deployment_id}` | `deployment.read` of `oauth2` |
| `getPlatformEvent` | `GET /platform/events/{event_id}` | `events.read` of `oauth2` |
| `getPlatformFlowDefinition` | `GET /platform/flow_definitions/{flow_definition_id}` | `flow_definition.read` of `oauth2` |
| `getPlatformFlowStep` | `GET /platform/flows/{flow_id}` | none |
| `getPlatformOAuthSettings` | `GET /platform/oauth_settings/{oauth_settings_id}` | `oauth_settings.read` of `oauth2` |
| `getPlatformPolicy` | `GET /platform/policies/{policy_id}` | `policy.read` of `oauth2` |
| `getPlatformPolicyRevision` | `GET /platform/policies/revisions/{revision_id}` | `policy.read` of `oauth2` |
| `getPlatformRelease` | `GET /platform/releases/{release_id}` | `release.read` of `oauth2` |
| `getPlatformSchema` | `GET /platform/schemas/{schema_id}` | `schema.read` of `oauth2` |
| `getPlatformVariable` | `GET /platform/variables/{variable_name}` | `variable.read` of `oauth2` |
| `listPlatformAdmins` | `GET /platform/admins` | `platform.read` of `oauth2` |
| `listPlatformBranding` | `GET /platform/branding` | `branding.read` of `oauth2` |
| `listPlatformConnectionRevisions` | `GET /platform/connections/{connection_id}/revisions` | `connection.read` of `oauth2` |
| `listPlatformDeploymentVariables` | `GET /platform/deployments/{deployment_id}/variables` | `deployment.read`, `variable.read` of `oauth2` |
| `listPlatformDeployments` | `GET /platform/deployments` | `deployment.read` of `oauth2` |
| `listPlatformEvents` | `GET /platform/events` | `events.read` of `oauth2` |
| `listPlatformFlowDefinitions` | `GET /platform/flow_definitions` | `flow_definition.read` of `oauth2` |
| `listPlatformPolicies` | `GET /platform/policies` | `policy.read` of `oauth2` |
| `listPlatformPolicyRevisions` | `GET /platform/policies/{policy_id}/revisions` | `policy.read` of `oauth2` |
| `listPlatformPreviews` | `GET /platform/previews` | `deployment.read` of `oauth2` |
| `listPlatformReleases` | `GET /platform/releases` | `release.read` of `oauth2` |
| `listPlatformSchemas` | `GET /platform/schemas` | `schema.read` of `oauth2` |
| `listPlatformVariables` | `GET /platform/variables` | `variable.read` of `oauth2` |
| `publishPlatformApplication` | `POST /platform/applications` | `application.write` of `oauth2` |
| `publishPlatformBranding` | `POST /platform/branding` | `branding.write` of `oauth2` |
| `publishPlatformConnection` | `POST /platform/connections` | `connection.write` of `oauth2` |
| `publishPlatformFlowDefinition` | `POST /platform/flow_definitions` | `flow_definition.write` of `oauth2` |
| `publishPlatformPolicy` | `POST /platform/policies` | `policy.write` of `oauth2` |
| `publishPlatformSchema` | `POST /platform/schemas` | `schema.write` of `oauth2` |
| `queryPlatformApplications` | `POST /platform/applications/query` | `application.read` of `oauth2` |
| `queryPlatformConnections` | `POST /platform/connections/query` | `connection.read` of `oauth2` |
| `queryPlatformDelegations` | `POST /platform/delegations/query` | `delegation.read` of `oauth2` |
| `removePlatformOrigin` | `POST /platform/origins/remove` | `origin.delete` of `oauth2` |
| `removePlatformPreview` | `POST /platform/previews/remove` | `deployment.write` of `oauth2` |
| `revokePlatformDelegation` | `POST /platform/delegations/{delegation_id}/revoke` | `delegation.delete` of `oauth2` |
| `revokePlatformRelease` | `POST /platform/releases/{release_id}/revoke` | `release.write` of `oauth2` |
| `rollbackPlatformDeployment` | `POST /platform/deployments/{deployment_id}/rollback` | `deployment.write` of `oauth2` |
| `rotatePlatformApplicationClientSecret` | `POST /platform/applications/{application_id}/client_secret/rotate` | `application.write` of `oauth2` |
| `setPlatformVariables` | `PATCH /platform/variables` | `variable.write` of `oauth2` |
| `submitPlatformFlowStep` | `POST /platform/flows/{flow_id}/submit` | none |
| `updatePlatform` | `PATCH /platform` | `project.write` of `oauth2` |
| `verifyPlatformAuthAttemptChallenge` | `POST /platform/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify` | `auth_attempt.write` of `oauth2` |
| `completeMyPlatformPasskeyRegistration` | `POST /platform/users/me/passkeys/registrations/{registration_id}` | none |
| `completePlatformUserPasskeyRegistration` | `POST /platform/users/{user_id}/passkeys/registrations/{registration_id}` | `user.write` of `oauth2` |
| `createMyPlatformPasskeyRegistration` | `POST /platform/users/me/passkeys/registrations` | none |
| `createPlatformSession` | `POST /platform/sessions` | `session.write` of `oauth2` |
| `createPlatformTeam` | `POST /platform/teams` | `team.write` of `oauth2` |
| `createPlatformTeamMembership` | `POST /platform/teams/{team_id}/memberships` | `team_membership.create` of `oauth2` |
| `createPlatformUser` | `POST /platform/users` | `user.write` of `oauth2` |
| `createPlatformUserPasskeyRegistration` | `POST /platform/users/{user_id}/passkeys/registrations` | `user.write` of `oauth2` |
| `deactivatePlatformTeam` | `DELETE /platform/teams/{team_id}` | `team.delete` of `oauth2` |
| `deleteMyPlatformIdentityLink` | `DELETE /platform/users/me/identity_links/{identity_link_id}` | none |
| `deleteMyPlatformPasskey` | `DELETE /platform/users/me/passkeys/{passkey_id}` | none |
| `deletePlatformTeamMembership` | `DELETE /platform/teams/{team_id}/memberships/{user_id}` | `team_membership.delete` of `oauth2` |
| `deletePlatformTeamRole` | `DELETE /platform/teams/{team_id}/memberships/{user_id}/role` | `team_membership.write` of `oauth2` |
| `deletePlatformUser` | `DELETE /platform/users/{user_id}` | `user.delete` of `oauth2` |
| `deletePlatformUserPasskey` | `DELETE /platform/users/{user_id}/passkeys/{passkey_id}` | `user.write` of `oauth2` |
| `exchangePlatformHandoff` | `POST /platform/sessions/exchange` | `session.write` of `oauth2` |
| `getMyPlatformPasswordState` | `GET /platform/users/me/password` | `user.read` of `oauth2` |
| `getMyPlatformSession` | `GET /platform/sessions/me` | none |
| `getMyPlatformSessionCsrfToken` | `GET /platform/sessions/me/csrf` | none |
| `getMyPlatformUser` | `GET /platform/users/me` | `user.read` of `oauth2` |
| `getMyPlatformUserSchema` | `GET /platform/users/me/schema` | `schema.read` of `oauth2` |
| `getPlatformSession` | `GET /platform/sessions/{session_id}` | `session.read` of `oauth2` |
| `getPlatformTeam` | `GET /platform/teams/{team_id}` | `team.read` of `oauth2` |
| `getPlatformTeamRole` | `GET /platform/teams/{team_id}/memberships/{user_id}/role` | `team_membership.read` of `oauth2` |
| `getPlatformUser` | `GET /platform/users/{user_id}` | `user.read` of `oauth2` |
| `getPlatformUserPasswordState` | `GET /platform/users/{user_id}/password` | `user.read` of `oauth2` |
| `listMyPlatformConsents` | `GET /platform/users/me/consents` | `user.read` of `oauth2` |
| `listMyPlatformIdentityLinks` | `GET /platform/users/me/identity_links` | `user.read` of `oauth2` |
| `listMyPlatformPasskeys` | `GET /platform/users/me/passkeys` | `user.read` of `oauth2` |
| `listMyPlatformSessions` | `GET /platform/users/me/sessions` | `session.read` of `oauth2` |
| `listMyPlatformTeams` | `GET /platform/users/me/teams` | `team.read` of `oauth2` |
| `listPlatformUserIdentityLinks` | `GET /platform/users/{user_id}/identity_links` | `user.read` of `oauth2` |
| `listPlatformUserPasskeys` | `GET /platform/users/{user_id}/passkeys` | `user.read` of `oauth2` |
| `listPlatformUserTeams` | `GET /platform/users/{user_id}/teams` | `user.read`, `team_membership.read` of `oauth2` |
| `queryPlatformSessions` | `POST /platform/sessions/query` | `session.read` of `oauth2` |
| `queryPlatformTeams` | `POST /platform/teams/query` | `team.read` of `oauth2` |
| `queryPlatformUsers` | `POST /platform/users/query` | `user.read` of `oauth2` |
| `revokeMyPlatformConsent` | `DELETE /platform/users/me/consents/{consent_id}` | none |
| `revokeMyPlatformConsents` | `DELETE /platform/users/me/consents` | none |
| `revokeMyPlatformSession` | `DELETE /platform/sessions/me` | none |
| `revokePlatformSession` | `DELETE /platform/sessions/{session_id}` | `session.delete` of `oauth2` |
| `revokePlatformUserConsents` | `DELETE /platform/users/{user_id}/consents` | `user.write` of `oauth2` |
| `setPlatformTeamRole` | `PUT /platform/teams/{team_id}/memberships/{user_id}/role` | `team_membership.write` of `oauth2` |
| `setPlatformUserPassword` | `PUT /platform/users/{user_id}/password` | `user.set_password` of `oauth2` |
| `updateMyPlatformPasskey` | `PATCH /platform/users/me/passkeys/{passkey_id}` | none |
| `updateMyPlatformUser` | `PATCH /platform/users/me` | `user.write` of `oauth2` |
| `updatePlatformTeam` | `PATCH /platform/teams/{team_id}` | `team.write` of `oauth2` |
| `updatePlatformUser` | `PATCH /platform/users/{user_id}` | `user.write` of `oauth2` |
| `evaluatePolicy` | `POST /projects/{project_id}/policies/evaluate` | `policy.read` of `oauth2` |
| `getPolicy` | `GET /projects/{project_id}/policies/{policy_id}` | `policy.read` of `oauth2` |
| `getPolicyRevision` | `GET /projects/{project_id}/policies/revisions/{revision_id}` | `policy.read` of `oauth2` |
| `listPolicies` | `GET /projects/{project_id}/policies` | `policy.read` of `oauth2` |
| `listPolicyRevisions` | `GET /projects/{project_id}/policies/{policy_id}/revisions` | `policy.read` of `oauth2` |
| `publishPolicy` | `POST /projects/{project_id}/policies` | `policy.write` of `oauth2` |
| `listProjectPreviews` | `GET /projects/{project_id}/previews` | `deployment.read` of `oauth2` |
| `removeProjectPreview` | `POST /projects/{project_id}/previews/remove` | `deployment.write` of `oauth2` |
| `addProjectOrigin` | `POST /projects/{project_id}/origins` | `origin.write` of `oauth2` |
| `completeProjectClaim` | `POST /projects/{project_id}/claim/complete` | none |
| `createProject` | `POST /projects` | `project.write` of `oauth2` |
| `createProjectClaim` | `POST /projects/{project_id}/claim/init` | `project.write` of `oauth2` |
| `getProject` | `GET /projects/{project_id}` | `project.write` of `oauth2` |
| `getProjectClaimStatus` | `GET /projects/{project_id}/claim/status` | `project.write` of `oauth2` |
| `getProjectClaimWindow` | `GET /projects/{project_id}/claim/window` | none |
| `listMyProjects` | `GET /platform/users/me/projects` | `project.read` of `oauth2` |
| `listProjectMembers` | `GET /projects/{project_id}/members` | `project.write` of `oauth2` |
| `queryProjects` | `POST /projects/query` | `project.write` of `oauth2` |
| `removeProjectOrigin` | `POST /projects/{project_id}/origins/remove` | `origin.delete` of `oauth2` |
| `updateProject` | `PATCH /projects/{project_id}` | `project.write` of `oauth2` |
| `buildRelease` | `POST /projects/{project_id}/releases/build` | `release.write` of `oauth2` |
| `createRelease` | `POST /projects/{project_id}/releases` | `release.write` of `oauth2` |
| `getRelease` | `GET /projects/{project_id}/releases/{release_id}` | `release.read` of `oauth2` |
| `listReleases` | `GET /projects/{project_id}/releases` | `release.read` of `oauth2` |
| `revokeRelease` | `POST /projects/{project_id}/releases/{release_id}/revoke` | `release.write` of `oauth2` |
| `createRoleAssignment` | `POST /projects/{project_id}/role_assignments` | `role_assignment.create` of `oauth2` |
| `deleteRoleAssignment` | `DELETE /projects/{project_id}/role_assignments/{role_assignment_id}` | `role_assignment.delete` of `oauth2` |
| `getRoleAssignment` | `GET /projects/{project_id}/role_assignments/{role_assignment_id}` | `role_assignment.read` of `oauth2` |
| `queryRoleAssignments` | `POST /projects/{project_id}/role_assignments/query` | `role_assignment.read` of `oauth2` |
| `getSchema` | `GET /projects/{project_id}/schemas/{schema_id}` | `schema.read` of `oauth2` |
| `listSchemas` | `GET /projects/{project_id}/schemas` | `schema.read` of `oauth2` |
| `publishSchema` | `POST /projects/{project_id}/schemas` | `schema.write` of `oauth2` |
| `search` | `POST /platform/search` | `project.write` of `oauth2` |
| `createSession` | `POST /projects/{project_id}/sessions` | `session.write` of `oauth2` |
| `exchangeHandoff` | `POST /projects/{project_id}/sessions/exchange` | `session.write` of `oauth2` |
| `getMySession` | `GET /projects/{project_id}/sessions/me` | none |
| `getMySessionCsrfToken` | `GET /projects/{project_id}/sessions/me/csrf` | none |
| `getSession` | `GET /projects/{project_id}/sessions/{session_id}` | `session.read` of `oauth2` |
| `querySessions` | `POST /projects/{project_id}/sessions/query` | `session.read` of `oauth2` |
| `revokeMySession` | `DELETE /projects/{project_id}/sessions/me` | none |
| `revokeSession` | `DELETE /projects/{project_id}/sessions/{session_id}` | `session.delete` of `oauth2` |
| `createSignIn` | `POST /projects/{project_id}/sign_ins` | `auth_attempt.write` of `oauth2` |
| `createSignUp` | `POST /projects/{project_id}/sign_ups` | `auth_attempt.write` of `oauth2` |
| `verifySignIn` | `POST /projects/{project_id}/sign_ins/{attempt_id}/verify` | `auth_attempt.write` of `oauth2` |
| `getLive` | `GET /livez` | none |
| `getReady` | `GET /readyz` | none |
| `createTeam` | `POST /projects/{project_id}/teams` | `team.write` of `oauth2` |
| `createTeamMembership` | `POST /projects/{project_id}/teams/{team_id}/memberships` | `team_membership.create` of `oauth2` |
| `deactivateTeam` | `DELETE /projects/{project_id}/teams/{team_id}` | `team.delete` of `oauth2` |
| `deleteTeamMembership` | `DELETE /projects/{project_id}/teams/{team_id}/memberships/{user_id}` | `team_membership.delete` of `oauth2` |
| `getTeam` | `GET /projects/{project_id}/teams/{team_id}` | `team.read` of `oauth2` |
| `queryTeams` | `POST /projects/{project_id}/teams/query` | `team.read` of `oauth2` |
| `updateTeam` | `PATCH /projects/{project_id}/teams/{team_id}` | `team.write` of `oauth2` |
| `completeMyPasskeyRegistration` | `POST /projects/{project_id}/users/me/passkeys/registrations/{registration_id}` | none |
| `completeUserPasskeyRegistration` | `POST /projects/{project_id}/users/{user_id}/passkeys/registrations/{registration_id}` | `user.write` of `oauth2` |
| `createMyPasskeyRegistration` | `POST /projects/{project_id}/users/me/passkeys/registrations` | none |
| `createMyPersonalAccessToken` | `POST /platform/users/me/personal_access_tokens` | `personal_access_token.create` of `oauth2` |
| `createUser` | `POST /projects/{project_id}/users` | `user.write` of `oauth2` |
| `createUserPasskeyRegistration` | `POST /projects/{project_id}/users/{user_id}/passkeys/registrations` | `user.write` of `oauth2` |
| `deleteMyIdentityLink` | `DELETE /projects/{project_id}/users/me/identity_links/{identity_link_id}` | none |
| `deleteMyPasskey` | `DELETE /projects/{project_id}/users/me/passkeys/{passkey_id}` | none |
| `deleteUser` | `DELETE /projects/{project_id}/users/{user_id}` | `user.delete` of `oauth2` |
| `deleteUserPasskey` | `DELETE /projects/{project_id}/users/{user_id}/passkeys/{passkey_id}` | `user.write` of `oauth2` |
| `getMyPasswordState` | `GET /projects/{project_id}/users/me/password` | `user.read` of `oauth2` |
| `getMyUser` | `GET /projects/{project_id}/users/me` | `user.read` of `oauth2` |
| `getMyUserSchema` | `GET /projects/{project_id}/users/me/schema` | `schema.read` of `oauth2` |
| `getUser` | `GET /projects/{project_id}/users/{user_id}` | `user.read` of `oauth2` |
| `getUserPasswordState` | `GET /projects/{project_id}/users/{user_id}/password` | `user.read` of `oauth2` |
| `listMyConsents` | `GET /projects/{project_id}/users/me/consents` | `user.read` of `oauth2` |
| `listMyIdentityLinks` | `GET /projects/{project_id}/users/me/identity_links` | `user.read` of `oauth2` |
| `listMyPasskeys` | `GET /projects/{project_id}/users/me/passkeys` | `user.read` of `oauth2` |
| `listMyPersonalAccessTokens` | `GET /platform/users/me/personal_access_tokens` | `personal_access_token.read` of `oauth2` |
| `listMySessions` | `GET /projects/{project_id}/users/me/sessions` | `session.read` of `oauth2` |
| `listMyTeams` | `GET /projects/{project_id}/users/me/teams` | `team.read` of `oauth2` |
| `listUserIdentityLinks` | `GET /projects/{project_id}/users/{user_id}/identity_links` | `user.read` of `oauth2` |
| `listUserPasskeys` | `GET /projects/{project_id}/users/{user_id}/passkeys` | `user.read` of `oauth2` |
| `listUserTeams` | `GET /projects/{project_id}/users/{user_id}/teams` | `user.read`, `team_membership.read` of `oauth2` |
| `queryUsers` | `POST /projects/{project_id}/users/query` | `user.read` of `oauth2` |
| `revokeMyConsent` | `DELETE /projects/{project_id}/users/me/consents/{consent_id}` | none |
| `revokeMyConsents` | `DELETE /projects/{project_id}/users/me/consents` | none |
| `revokeMyPersonalAccessToken` | `DELETE /platform/users/me/personal_access_tokens/{personal_access_token_id}` | `personal_access_token.delete` of `oauth2` |
| `revokeUserConsents` | `DELETE /projects/{project_id}/users/{user_id}/consents` | `user.write` of `oauth2` |
| `setUserPassword` | `PUT /projects/{project_id}/users/{user_id}/password` | `user.set_password` of `oauth2` |
| `updateMyPasskey` | `PATCH /projects/{project_id}/users/me/passkeys/{passkey_id}` | none |
| `updateMyUser` | `PATCH /projects/{project_id}/users/me` | `user.write` of `oauth2` |
| `updateUser` | `PATCH /projects/{project_id}/users/{user_id}` | `user.write` of `oauth2` |
| `deleteVariable` | `DELETE /projects/{project_id}/variables/{variable_name}` | `variable.write` of `oauth2` |
| `getVariable` | `GET /projects/{project_id}/variables/{variable_name}` | `variable.read` of `oauth2` |
| `listVariables` | `GET /projects/{project_id}/variables` | `variable.read` of `oauth2` |
| `setVariables` | `PATCH /projects/{project_id}/variables` | `variable.write` of `oauth2` |

### Security schemes

- `sessionCookie`: The session cookie issued at session creation or superseding handoff exchange. A browser holds it as `__Host-zitadel_session`, with `Secure`. Over plain http to a loopback host (`localhost`, `127.0.0.1`, `::1`) the server sets it as `zitadel_session` instead, without `Secure` or the prefix, so that Safari keeps it, and accepts that name there too; `__Host-zitadel_session` takes precedence. A program sends `__Host-zitadel_session` over any transport. A missing or invalid cookie yields `401` with code `auth.unauthorized` and the message `Missing or invalid session token.` Cross-site request forgery (CSRF) protection: a state-changing request that this cookie authenticates must come from the same origin. A cross-site browser request is refused with `403` and code `auth.csrf_invalid`. Every such request must also send the session's token from `GET /sessions/me/csrf` in the `X-Zitadel-CSRF` header, or it answers the same `403`. The only exceptions are the `POST …/query` reads and `POST /invitations/lookup`, which need no token. Safe methods (`GET`) are not checked. A request a project secret authenticates is not affected.

### Credentials

Each credential comes from, in order: the argument you pass or a callback (a
bearer token or API key can come from a callback that is called on every
request, which suits a rotating or short-lived credential; passing both is
refused), then an environment variable read once when the authenticator is
built (an empty value counts as unset). A credential found nowhere
fails when the authenticator (and so the client) is built.
The authenticator of each security scheme reads its own variables:

| Security scheme | Credential | Environment variable |
|---|---|---|
| `oauth2` | `clientId` | `ZITADEL_NEXT_GEN_CLIENT_ID` |
| `oauth2` | `clientSecret` | `ZITADEL_NEXT_GEN_CLIENT_SECRET` |
| `oauth2` | `redirectUri` | `ZITADEL_NEXT_GEN_REDIRECT_URI` |
| `sessionCookie` | `apiKey` | `ZITADEL_NEXT_GEN_API_KEY` |

`ZITADEL_NEXT_GEN_TOKEN`, `ZITADEL_NEXT_GEN_API_KEY`, `ZITADEL_NEXT_GEN_USERNAME` and
`ZITADEL_NEXT_GEN_PASSWORD` are the variables of the base authenticators, which
`Client.withToken` uses. Set the `envVarPrefix` option to change the prefix.
The browser has no environment: pass `environment:` a map.

```dart file
import 'package:zitadel_client/zitadel_client.dart';

Client clientWithRotatingToken(Future<String> Function() readToken) {
  return Client.withToken(
    host: 'https://api.example.com',
    tokenProvider: () async => await readToken(),
  );
}
```

The authorization-code flow (also through OpenID Connect) is protected with
PKCE `S256`: `buildAuthorizationUrl` adds `code_challenge` and
`code_challenge_method=S256`, keeps the matching verifier in the authenticator,
and `exchangeCode` sends it as `code_verifier`.

### Credentials per security scheme

Client takes one optional credential for each security scheme of the API, named after the scheme: `oauth2`, `sessionCookie`. Each operation uses the credential of the scheme its spec names; there is no per-call override. An optional `authenticator` serves any operation no scheme credential matches. The client is refused when it gets no credential at all.

### Cookie parameters

A cookie parameter is sent exactly as you give it when every character is a legal RFC 6265 cookie-octet: printable ASCII except space, double quote, comma, semicolon and backslash. A value with any other character fails with `ArgumentError` before any request is sent, so percent-encode such a value first. The SDK never encodes a cookie value for you.

### Errors

`ApiException` and every subclass carry `requestMethod` and `requestPath` (the
path only, never the query string). `toString` writes them on a `Request:` line
after the HTTP status code, as `Request: GET /items/7`, and the message is
what the server sent, or `API returned status code 404` when it sent no words. `NetworkException` and
`NetworkTimeoutException` carry them too.

When a body fails to decode inside a nested value, the error text ends with the path of the property, such as `items[2].price`.

### Operations with several success responses

When an operation declares several 2xx responses with different schemas, it returns a union, and the body is decoded as the schema of the status code the server answered with, never by guessing from its shape. `isVariant` tells which schema it holds and `asVariant` reads it. `match` takes one function per variant and returns the result of the one that holds, so a variant the document gains later is a compile error and not a missed case; a union with a variant that is a list, a typed map or bytes has no `match`.

### Models

Models are immutable: every field is `final`. `copyWith` returns a changed copy
and leaves the original alone; a field you leave out keeps its value, and a
nullable field is cleared by passing `null`. The collections inside a model are
shared with the copy, not duplicated.

### Closing the client

`client.close()` closes the client, and closing it twice does nothing more. The client is marked closed at once, so a call that starts afterwards fails with `StateError`. A call already in flight finishes, retries included, and the connections the SDK created are released when the last one ends. Streams that are still open are cancelled. The SDK never closes a `package:http` client you supplied.

### Response compression

The SDK sends `Accept-Encoding: gzip, deflate` and decodes either; it has no
built-in `br` or `zstd` codec. In the browser `fetch` negotiates and decodes the
encoding itself.

To decode an encoding the SDK has no codec for, register a decoder on the transport options: `TransportOptions.builder().contentDecoder('zstd', (encoded) => zstd.decode(encoded))`. A decoder is a function from the encoded body bytes to the decoded bytes. On a buffered call the name is advertised in `Accept-Encoding` after the built-in codecs and a body sent with that encoding is decoded through your decoder, which replaces a built-in codec of the same name. A streamed call advertises only the built-in codecs. No codec library is bundled.

### Logging

The SDK logs nothing unless you add the logging hook: `Client(authenticator: authenticator, callHook: LoggingCallHook())`. It writes to the logger `zitadel_client` of `package:logging`, or to one of your own with `LoggingCallHook(logger)`; the fields are a map in the `object` of the record.

A call then writes one `FINE` record when it ends, with the fields `operation.name`, `http.request.method`, `server.address`, `url.template`, `http.response.status_code`, `http.client.request.duration` (seconds), `http.request.attempts` (one more than the retries; the replay after a `401` is not counted), `http.request.body.size` (bytes before compression; none for a streamed or multipart body), `http.response.body.size` (the `Content-Length`), `http.response.content_type`, `error.type`, `http.response.request_id` (the `x-request-id` the server sent) and `trace_id`; a field with no value is left out. Each retry writes one `WARNING` record before its wait, with the first four of those fields, the status, `trace_id`, `retry.reason` (`timeout`, `rate_limit`, `status` or `network_error`), `retry.attempt` and `retry.delay` (seconds). At level `FINEST` it also writes the names of the headers, never their values. The only header values in a record are the media type, the `Content-Length` and the `x-request-id` of the response. No record holds any other header value, a query string, a body, the URL that was sent or a credential, and a failure is not logged as an error, because you receive it.

A hook of your own reads the size of the request body from `outcome.requestBodySize`. The fields that a span also has are named like the attributes of the OpenTelemetry hook. Put the logging hook after that one in `chainCallHooks`, and `trace_id` is the trace of the call. The SDK does not use the OpenTelemetry logs API: connect `package:logging` to OpenTelemetry in your application.

Set `TransportOptions.builder().injectRequestId(true)` to correlate with server logs.

### Configuration and transport options

`Configuration` holds what belongs to the API (the base URL and the default headers) and `TransportOptions` holds how bytes travel (proxy, TLS, timeout, retries and redirects). They stay two objects on purpose: one transport can serve several APIs, and one API can be reached through different transports.

### Default query parameters

`Client(authenticator: authenticator, defaultQueryParams: map)` (or `Configuration.builder().defaultQueryParams(map)`) sets query parameters once for every request, for example a tenant or an API version. A value is a string, a number, a boolean or a list of them, and a parameter the call sends itself under the same name wins. Like a default header it goes to every URL the client calls, and never to the OAuth2 token endpoint or the OpenID Connect discovery document.

### Versioning

The version of this package is `0.0.1`. It is the version the generator was given and is not derived from the API document, so raise it when you generate from a changed document. The package follows semantic versioning: the clients, the options, the models and the errors are its public API. The oldest supported runtime is under Requirements, and it moves up when that release reaches its end of life.

## Development

The package has a `Makefile` with a target for each step below.

### Build

```bash
dart pub get
```

### Test

```bash
dart test
```

### Format and lint

The Dart toolchain bundles the formatter, linter, static analyser, and
upgrade tool. No additional tools need to be installed.

| Tool        | Command                | Notes                                                |
|-------------|------------------------|------------------------------------------------------|
| Formatter   | `dart format .`        | Built into the Dart SDK                              |
| Linter      | `dart analyze`         | Uses `package:lints/recommended.yaml`                |
| Analyser    | `dart analyze`         | Strict casts, inference and raw types (`analysis_options.yaml`) |
| Auto-fix    | `dart fix --apply`     | Applies analyser-suggested fixes (Rector-equivalent) |

### Dependency audit

`dart pub get` and `dart pub outdated` name the dependencies that have a known security advisory.

### Package

- Name: `zitadel_client`
- Version: `0.0.1`

## Platform notes

**Platform support.** The HTTP transport ships in two variants selected automatically at compile time
by a conditional export (`default_api_client.dart`); both share a single
`AbstractApiClient` built on `package:http`, so redirect handling, multipart
encoding, decompression, charset decoding, and header injection are identical
everywhere:

- **Native** (Dart VM, Flutter mobile/desktop, server) uses a `dart:io`
  `HttpClient` via `IOClient`, with full support for proxy routing, custom CA
  certificates, and TLS-verification toggling.
- **Flutter Web** (and any `dart2js`/`wasm` target) uses `package:http`'s
  `BrowserClient`, importing no `dart:io`, so the package compiles and runs in
  the browser. Proxy / custom-CA / TLS-off are not expressible through the
  browser's `fetch`, so requesting one throws an `ArgumentError` at construction
  rather than being silently ignored; everything else works unchanged. The
  gzip-lie response hardening is a native-only extra (the browser already
  decodes `Content-Encoding`).

**`ClientException` shares its name with `package:http`.** The SDK's `ClientException` (every 4xx response) has the same name as
`package:http`'s `ClientException`. A file that imports both must import
`package:http` with a prefix, for example
`import 'package:http/http.dart' as http;`, and refer to its type as
`http.ClientException`. The SDK itself imports `package:http` that way.

## Caveats

### Decimal precision

Dart's `jsonDecode` returns a `num` (the union of `int` and `double`).
On the Dart VM (Flutter mobile and desktop, servers) an integer literal
that fits in 64 bits stays an exact `int`, so `format: int64` values such
as Twitter / X, Snowflake and Discord IDs are preserved. Compiled to
JavaScript (Flutter web) `int` is a double, so integers above 2^53
(9 007 199 254 740 991) lose precision there.

A `format: decimal` value is a `Decimal` from the `decimal` package,
exported by this package, whether the schema is a `type: number` or a
`type: string`. The digits are read from the text of the response, never
through a `double`, so `12.345678901234567890123` keeps every digit, and a
number is written back as a bare JSON number in plain notation. A
`type: string` decimal is read only from a JSON string and written back as
one. A decoded `Decimal` is written back with the decimal places it was
read with, so `"12.50"` stays `"12.50"`.

A bare `type: number` with no format is still stored as a `double`, so
it loses exact decimal representation: `0.1 + 0.2` is
`0.30000000000000004`. Do not do arithmetic on prices, balances, or
other money-typed fields typed that way; ask for `format: decimal` in
the API description instead.

### Optional and nullable

A property that is optional and a property that is nullable are both a nullable type (`T?`), so a missing key and an explicit `null` read the same once decoded, and neither is written back. A property that is required and nullable must be present when decoding and is always written, as `null` when it has no value. A required nullable query parameter is kept the same way: when its value is `null` the key is still sent, with an empty value (`?key=`).

### Unknown enum values and discriminators

An enum value the document does not list, and a discriminator value that maps to no schema, fail loudly with `SerializationException` when a response is decoded. They are never replaced by a default or kept as a raw value, so generate the SDK again when the API adds a value.

### Response headers

Every line of a header the server repeats is kept as its own value, in the order received, and nothing is joined. Names match without regard to case. `value(name)` returns the first value and `values(name)` returns every value, so a `Set-Cookie` whose `Expires` contains a comma comes back intact.

### Schema constraints

The constraints `pattern`, `minLength`, `maxLength`, `minimum`, `maximum`,
`multipleOf`, `minItems` and `maxItems` are validated by the server. The
generated models do not check them: Dart has no validation in its model layer
(the models are plain immutable classes), so a value outside a constraint is
sent as given and rejected by the server. The only client-side checks are the
type checks the models make while decoding and the presence of required
properties. If you want fast-fail validation before the network round trip,
plug in a JSON Schema validator library.

A `uniqueItems` array is held in a `Set` and written in a defined order,
whatever order its members were added in: strings in code point order and
numbers in numeric order, so equal sets always give the same bytes. Do not
rely on the order of any other kind of member.

Constraint validation can be turned on with the `validateConstraints` configuration option, which is off by default. The SDK then checks every request body against the `minLength`, `maxLength`, `pattern`, `minimum`, `maximum`, `exclusiveMinimum`, `exclusiveMaximum`, `multipleOf`, `minItems`, `maxItems`, `minProperties` and `maxProperties` keywords of its schema and of the models it holds before the request is sent, and refuses a body that breaks one with an argument error such as `Invalid request body: label must be at least 2 characters long`. Responses are never checked, and a pattern the regular expression engine cannot compile is not enforced.

## Not supported

### Webhooks and callbacks

This SDK is **client → server** only. Spec entries describing
server-initiated calls — OAS 3.1 top-level `webhooks` and OAS 3.0
per-operation `callbacks` — are intentionally skipped during code
generation. If you need to receive webhook deliveries, write the
handler yourself and use this SDK only to deserialize the incoming
payload (e.g. by reusing the relevant request-body model).

### XML bodies and `nodeType`

Request and response bodies in `application/xml` and the `xml` keywords of a schema (`name`, `attribute`, `wrapped`, `nodeType`) are not generated. An operation that declares only XML has no usable body in this SDK, so encode and decode the XML yourself.

### Link Objects

OpenAPI Link Objects are ignored. Make the follow-up call yourself.

### Mutual TLS security schemes

`mutualTLS` security schemes produce no authenticator. Configure the client certificate on your own `package:http` client and pass it as described under Custom HTTP client.

### Conditional-required validation (`dependentRequired` / `dependentSchemas`)

JSON Schema 2019-09 keywords for "if field X is present, field Y is
also required" are **not enforced** by this SDK. No mainstream
OpenAPI client codegen implements them. The server is the authoritative
validator; if you want client-side checking, plug in a JSON Schema
validator library for your language.

### SOCKS proxies

`TransportOptionsBuilder.proxy()` accepts only `http://` and `https://` URLs.
Passing a `socks://`, `socks4://`, or `socks5://` scheme is rejected
at construction time with a clear error. SOCKS support would
require enabling extra dependencies / feature flags on the underlying
HTTP library in every one of the 12 SDKs we generate, with non-trivial
API divergence; we explicitly chose not to. If you need SOCKS, route
through a local HTTP-CONNECT bridge or configure it at the OS level.

### `LICENSE` file is not auto-emitted

The package manifest declares MIT, but no `LICENSE` / `LICENSE.md` file
is generated alongside the sources. Drop the appropriate license text
into the generated tree as part of your release pipeline before
publishing to a registry — most registries warn or block on a missing
file, and the GitHub license auto-detect cannot pick up a manifest-only
declaration.
