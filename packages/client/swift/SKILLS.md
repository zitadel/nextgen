# Zitadel NextGen SDK - AI Agent Reference

## Installation

Add to your `Package.swift`:

```text
dependencies: [
    .package(url: "https://github.com/your-org/ZitadelClient", from: "0.0.1")
]
```

Then add `ZitadelClient` as a dependency of your target.

## Quick Start

```swift statements
import Foundation
import ZitadelClient

let environment = ProcessInfo.processInfo.environment
guard let host = environment["ZITADEL_NEXT_GEN_BASE_URL"] else {
    throw ConfigurationException.invalidArgument("ZITADEL_NEXT_GEN_BASE_URL is not set")
}
guard let token = environment["ZITADEL_NEXT_GEN_TOKEN"] else {
    throw ConfigurationException.invalidArgument("ZITADEL_NEXT_GEN_TOKEN is not set")
}
let client = try Client.withToken(host: host, accessToken: token)
defer { client.close() }
try await client.system.getLive()
```

## Authentication

All authentication is handled via `Authenticator` implementations passed to the client constructor.

### Security schemes

- `sessionCookie`: The session cookie issued at session creation or superseding handoff exchange. A browser holds it as `__Host-zitadel_session`, with `Secure`. Over plain http to a loopback host (`localhost`, `127.0.0.1`, `::1`) the server sets it as `zitadel_session` instead, without `Secure` or the prefix, so that Safari keeps it, and accepts that name there too; `__Host-zitadel_session` takes precedence. A program sends `__Host-zitadel_session` over any transport. A missing or invalid cookie yields `401` with code `auth.unauthorized` and the message `Missing or invalid session token.` Cross-site request forgery (CSRF) protection: a state-changing request that this cookie authenticates must come from the same origin. A cross-site browser request is refused with `403` and code `auth.csrf_invalid`. Every such request must also send the session's token from `GET /sessions/me/csrf` in the `X-Zitadel-CSRF` header, or it answers the same `403`. The only exceptions are the `POST …/query` reads and `POST /invitations/lookup`, which need no token. Safe methods (`GET`) are not checked. A request a project secret authenticates is not affected.

### Bearer Token

```swift file
import ZitadelClient

func makeClient() throws -> Client {
    let authenticator = try BearerAuthenticator(host: "https://api.example.com", token: "your-token")
    return try Client(authenticator: authenticator)
}
```

### API Key

```swift file
import ZitadelClient

func makeClient() throws -> Client {
    let authenticator = try ApiKeyAuthenticator(
        host: "https://api.example.com", keyParamName: "key-name", apiKey: "key-value", location: .header)
    return try Client(authenticator: authenticator)
}
```

### OAuth2 Client Credentials

```swift file
import ZitadelClient

func makeClient() throws -> Client {
    let authenticator = OAuth2ClientCredentialsAuthenticator(
        host: "https://api.example.com",
        clientID: "client-id",
        clientSecret: "client-secret",
        tokenURL: "https://auth.example.com/token")
    return try Client(authenticator: authenticator)
}
```

### OAuth2 Authorization Code

```swift file
import ZitadelClient

func makeClient() throws -> Client {
    let authenticator = OAuth2AuthorizationCodeAuthenticator(
        host: "https://api.example.com",
        clientID: "client-id",
        clientSecret: "client-secret",
        authorizationURL: "https://auth.example.com/authorize",
        tokenURL: "https://auth.example.com/token",
        redirectURI: "https://app.example.com/callback")
    return try Client(authenticator: authenticator)
}
```

### Credentials per security scheme

`Client(host:...)` takes one optional ``Authenticator`` per security scheme, named after the scheme: `oauth2`, `sessionCookie`. Each operation uses the credential of the first scheme its own spec lists that you gave the client; there is no per-call authenticator, an operation declared with `security: []` carries none, and an operation none of whose schemes has a credential uses the authenticator of `Client(authenticator:)` if the client was built from one and sends none otherwise.

### Credentials from the environment

`Client.fromEnvironment()` reads `ZITADEL_NEXT_GEN_BASE_URL` and `ZITADEL_NEXT_GEN_TOKEN` once, when the client is built (an empty value is unset); the `host`, `token` and `tokenProvider` arguments win, and a missing host or credential throws `ConfigurationException.invalidArgument`.

Each scheme authenticator takes its credentials as optional arguments and reads the variable below when one is left out (an empty value is unset); a credential found in neither place throws `ConfigurationException.invalidArgument` when the authenticator is built.

- `oauth2` `clientId`: `ZITADEL_NEXT_GEN_CLIENT_ID`
- `oauth2` `clientSecret`: `ZITADEL_NEXT_GEN_CLIENT_SECRET`
- `oauth2` `redirectUri`: `ZITADEL_NEXT_GEN_REDIRECT_URI`
- `sessionCookie` `apiKey`: `ZITADEL_NEXT_GEN_API_KEY`

### OAuth2 token lifecycle

#### Async authentication

OAuth2 authenticators resolve the access token by making an HTTP call to the token endpoint, which happens before the request carrying it is sent.

#### Refresh tokens

When an OAuth2 grant (Authorization Code, Password, or OpenID Connect) returns a `refresh_token` alongside the access token, the generated `OAuth2TokenManager` will automatically use `grant_type=refresh_token` to obtain a fresh access token when the cached one expires. If the refresh attempt fails (for example because the refresh token itself has been revoked or has expired), the token manager falls back to re-running the original grant. Client Credentials never receives a refresh token; that flow always re-runs the client-credentials grant.

#### Expired tokens

When an OAuth2 or OpenID Connect call is answered with 401, the cached access token is dropped (the refresh token is kept) and the request is sent once more with fresh headers. A second 401 is reported as `UnauthorizedException`. A single-use body, or a multipart body with a single-use file part, is not sent again. API key, basic and bearer authenticators never send a request again unless a challenge callback gives new credentials, and a call that carries its own `Authorization` header is never sent again. The README shows step-up authentication and CIBA with such a callback.

#### PKCE

The authorization code and OpenID Connect flows use PKCE with S256 (RFC 7636). `buildAuthorizationURL` adds the `code_challenge` to the URL and keeps the matching verifier in the authenticator, and `exchangeCode` sends it as `code_verifier`. Build the URL and exchange the code on the same authenticator.

#### Token caching

The token manager caches the access token in memory and refreshes it before its declared expiry, by one safety margin of `60` seconds or half of the token's lifetime, whichever is smaller. The margin avoids a race where a token returned by `/token` could be rejected by the API moments later because the clocks of the two services drift. A token valid for 60 seconds is therefore reused for 30 seconds. A token response without `expires_in` is cached until the API answers 401 or the token is invalidated.

#### Saving and revoking a token

An OAuth2 or OpenID Connect authenticator keeps its token in memory. To use it again in a later process, save the token that `setTokenListener` hands you after every grant and refresh, and give it to `restoreToken` before the first call. `setTokenParams` adds parameters such as `audience` to every token request. `revokeToken` ends the token at the revocation URL of the server (RFC 7009) and forgets it, for a sign-out. The URL is the argument of the call, or else the one set with `setRevocationURL`, which starts as the `x-revocation-url` of the security scheme; with neither, the call fails and nothing is sent. A refused revocation keeps the token, so the call can be repeated.

#### Client authentication method

OAuth2 clients can transmit their `client_id` and `client_secret` to the token endpoint two ways (RFC 6749 §2.3.1):

- `ClientAuthMethod.body` (default) sends them as `application/x-www-form-urlencoded` parameters in the request body.
- `ClientAuthMethod.basic` sends them as an HTTP Basic `Authorization` header.

Override the default if your authorization server only accepts one form:

```swift file
import ZitadelClient

func makeAuthenticator() -> OAuth2ClientCredentialsAuthenticator {
    OAuth2ClientCredentialsAuthenticator(
        host: "https://api.example.com",
        clientID: "client-id",
        clientSecret: "client-secret",
        tokenURL: "https://auth.example.com/token",
        clientAuthMethod: .basic)
}
```

## Servers

If the OpenAPI spec defines multiple servers, the generated `Servers` enum exposes each as a `ServerConfiguration` static property (e.g., `Servers.server0`, `Servers.server1`, ...) plus a `Servers.all` array. A server the spec gives a name is also found by that name with `Servers.byName("name")`, which fails with `ConfigurationException.invalidArgument` when no server has the name. Pass the desired server's URL to the client:

```swift file
import ZitadelClient

func makeClient() throws -> Client {
    try Client(host: Servers.server0.url(), accessToken: "your-token")
}
```

## Testing

The `Authenticator` protocol is the seam for tests: substitute a fake authenticator that returns a known header map, and assert your code calls the API the way you expect.

```swift file
import ZitadelClient

struct FakeAuthenticator: Authenticator {
    func host() -> String { "https://api.example.com" }
    func authHeaders() async throws -> [String: String] {
        ["Authorization": "Bearer test-token"]
    }
    func queryParams() -> [String: String] { [:] }
    func cookieParams() -> [String: String] { [:] }
}

func makeClient() throws -> Client {
    try Client(authenticator: FakeAuthenticator())
}
```

## Error Handling

Every error the SDK raises for a call derives from the root error `OpenAPIException`. The error hierarchy is:

- `OpenAPIException` (root)
  - `SerializationException` (a request or response body could not be encoded or decoded)
  - `OAuth2ServerException` (the token endpoint answered with a non-2xx status)
  - `OAuth2TokenException` (the token endpoint answered 2xx with a body that is not a token response)
  - `ApiException` (the API answered with an error, or the request could not be sent)
    - `ClientException` (4xx)
      - `BadRequestException` (400)
      - `UnauthorizedException` (401)
      - `ForbiddenException` (403)
      - `NotFoundException` (404)
      - `ConflictException` (409)
      - `UnprocessableEntityException` (422)
      - `TooManyRequestsException` (429)
      - `PaymentRequiredException` (402)
      - `MethodNotAllowedException` (405)
      - `RequestTimeoutException` (408)
      - `GoneException` (410)
      - `PayloadTooLargeException` (413)
      - `UnsupportedMediaTypeException` (415)
      - `LockedException` (423)
    - `ServerException` (5xx)
      - `InternalServerErrorException` (500)
      - `NotImplementedException` (501)
      - `BadGatewayException` (502)
      - `ServiceUnavailableException` (503)
      - `GatewayTimeoutException` (504)
    - `NetworkException` (no HTTP response, status 0)
      - `NetworkTimeoutException` (the request timed out, status 0)

```swift file
import ZitadelClient

func getApplicationOrReport(client: Client, projectId: String, applicationId: String, options: GetApplicationOptions?) async throws {
    do {
        let result = try await client.applications.getApplication(projectId: projectId, applicationId: applicationId, options: options)
        print(result)
    } catch let error as NotFoundException {
        print("Not found: \(error)")
    } catch let error as ClientException {
        print("Client error \(error.statusCode): \(error)")
    } catch let error as ServerException {
        print("Server error: \(error)")
    } catch let error as ApiException {
        print("API error: \(error)")
    } catch let error as SerializationException {
        print("Body could not be encoded or decoded: \(error)")
    } catch let error as OAuth2ServerException {
        print("Token request refused with status \(error.statusCode): \(error)")
    } catch let error as OAuth2TokenException {
        print("Unusable token response: \(error)")
    }
}
```

Every `ApiException` has `requestMethod` and `requestPath` (no query string), and its message is what the server sent, or `API returned status code 404` when it sent no words, while its `errorDescription` shows the request on a `Request:` line, such as `Request: GET /items/7`.

A mistake in how the SDK is configured or called (a bad proxy URL, a missing required parameter, a closed client) is a `ConfigurationException`, which is not part of this hierarchy.

## Configuration

### Custom Transport Options

```swift file
import ZitadelClient

func makeClient(authenticator: any Authenticator) throws -> Client {
    let transport = try TransportOptions.builder()
        .proxy("http://proxy:3128")
        .timeout(5000)
        .build()

    return try Client(authenticator: authenticator, transportOptions: transport)
}
```

### Retries

Failed calls are retried automatically: `TransportOptions.builder().maxRetries(n)` sets the count (default 2, `0` disables). The SDK retries network errors that happened before a response and statuses 408, 409, 429 and 500 to 599 except 501, waiting 0.5 s doubling to 8 s with 25% jitter or the server's `Retry-After` (seconds or HTTP date, capped at 60 s). The `timeout` stays the one end-to-end budget, a single-use `BodySource` is never retried, and each retry re-applies the authentication headers. `shouldRetry` in the per-call options is given each failed attempt and the decision of the SDK, and its answer decides for that call. An operation whose document sets `x-fern-retries` with `disabled: true` is sent once.

`TransportOptionsBuilder().idempotencyHeader("Idempotency-Key")` (off by default) adds one generated key to every call whose method is not GET, HEAD, OPTIONS or TRACE; every retry of the call sends the same value, and a key you send yourself is kept.

`TransportOptionsBuilder.clock(_:)` injects the clock the SDK reads time from and waits on: a value conforming to `SDKClock` (by default `.system`) that supplies the time for token expiry, `Retry-After` dates and call deadlines, and the waits for retries and reconnects. A test passes a clock it moves forward itself, so nothing waits in real time. `TransportOptionsBuilder.jitter(_:)` turns off the random jitter on retry waits, which is on by default, so each wait is exactly the computed delay.

`TransportOptionsBuilder.contentDecoder(_:_:)` registers a response decoder for a `Content-Encoding` the SDK has no codec for: on a buffered call the name is advertised in `Accept-Encoding` after the built-in codecs and a body sent with it is decoded through the decoder, a function from the encoded body bytes to the decoded bytes.

`TransportOptions.builder().maxResponseBytes(n)` bounds a buffered response body to `n` bytes (off by default): a body that passes it, on the wire or once decompressed, fails with `ResponseTooLargeException` and is never retried. A streamed response is not bounded by it.

### Streaming

An operation whose success response is binary (an octet stream, an image, `type: string, format: binary`) returns a `ByteStream` instead of the whole body in memory, so a large download never has to fit in memory. The call returns as soon as the response headers arrive, and the body is read as you consume it. A `ByteStream` has the status code, the lower-cased headers and an idempotent `close()` that aborts the connection instead of draining it, so close it when you stop early (`defer`). `readAll()` reads the rest into memory and leaves the stream closed.

The call `timeout` covers the wait for the response headers and stops there. `idleTimeout` (in `TransportOptions`, default 60 seconds, `0` or `nil` disables it) bounds the gap between two reads of the body and raises `NetworkTimeoutException`. Retries, redirects, token refresh and the error contract apply up to the headers exactly as for a buffered call; a request is never retried after the first body byte, and a non-2xx status raises the usual typed error with its body read up to 64 KiB and never returns a stream. A connection reset, or a body that ends before its declared `Content-Length`, raises `StreamException`, a `NetworkException` with status 0. `client.close()` cancels the streams that are still open, and their next read raises the closed-client error. A custom transport that does not implement `sendStreaming` fails a stream call with `ConfigurationException.unsupported` naming it, and its buffered calls keep working.

An operation whose request body is raw binary (`type: string, format: binary`) takes a `BodySource` instead of buffering the bytes, so a large upload never has to fit in memory. A `BodySource` is replayable, made with `BodySource.of(data)`, `BodySource.ofFile(url)` or `BodySource.fromFactory(factory)` (a factory that opens a fresh sequence each time), or single use, made with `BodySource.once(stream)`. The body is sent as it is read: a known length (bytes, a file, or a length you pass) goes out as `Content-Length` and an unknown length is sent chunked. A replayable body is read again for a retry after a 5xx, a 429 or a network error and for a 307 or 308 redirect. A single-use body is never retried, so the original error is raised unchanged, and a 307 or 308 is refused with `Refusing to replay a streamed request body`; it is never buffered to make a replay possible. The SDK never closes a stream you pass to `once` and closes the streams it opens itself from a file or a factory. A 401 that refreshes the token follows the same rule, and an event stream request with a single-use body is never reconnected. A multipart file part is a `BodySource` too, and it is streamed: the parts are sent in order and each file part is read from its source as the body is sent, never held whole in memory, with `Content-Length` when every part's length is known and chunked otherwise. A multipart body is sent again for a retry, a redirect or a token refresh only when every file part is replayable.

An operation whose success response is JSON Lines (`application/x-ndjson`, `application/jsonl`, `application/jsonlines`), a JSON text sequence (`application/json-seq`, or a `+json-seq` type such as `application/geo+json-seq`) or server-sent events (`text/event-stream`) has no buffered method. It has a `<operation>Stream` method that takes the operation's parameters, its options object and a trailing `StreamOptions`, and returns a `JsonLinesStream<T>` of the schema type or an `SseStream<T>` of `ServerSentEvent<T>` (`id`, `event`, `data`, `retry` and the raw `data` text; `T` is the schema of the `data`, or a string). Iterate it, and close it when you stop early. A JSON Lines line or JSON sequence record that does not decode or is `null`, and a line or event longer than `maxEventBytes` (1 MiB), raise `SerializationException` and end the stream. A JSON sequence record starts with the RS byte (0x1E) and may span lines; a body with no RS byte is an error naming record 1.

An event stream reconnects when the connection ends, fails or stays silent for the idle timeout: it asks again with fresh headers and `Last-Event-ID`, waits the server's `retry` value or `reconnectDelay` (1 second, doubling to 30 seconds with jitter), and raises the last failure after `maxReconnects` failures in a row without an event (5; 0 for a request with a body; `-1` is unlimited). It never reconnects after a 204, a status other than 408, 429 and 5xx, a response that is not `text/event-stream`, a cancellation or `client.close()`. An event named `error` raises `ApiException` with the response status and the data as its body, and a comment line such as a heartbeat counts as activity for the idle timeout. The generator option `sseTerminator` names a data value (such as `[DONE]`) that ends the stream and is not delivered. `StreamOptions` also takes `idleTimeout` and `lastEventId`.

### Pagination

An operation that returns a list one page at a time has a `<operation>Pages` method next to its plain method. It takes the same parameters in the same order and returns a `Paginator<T, C>`, where `T` is the item type and `C` is the type of the cursor parameter. The method sends no request: the first request goes out when you first read an item or a page, and each next request goes out only when you ask for more, so stopping early sends nothing further and leaves nothing to close. Read the items with `for try await item in paginator`, or the pages with `pages()`, an `AsyncSequence` of `Page<T, C>` whose values have `items`, `nextCursor` and `result`, the same `ApiResult` that the `WithHTTPInfo` variant returns, so the status and headers stay reachable. Reading again starts again from the starting position.

```swift file
import ZitadelClient

func readEverything(client: Client, projectId: String) async throws {
    let list = client.branding.listBrandingPages(projectId: projectId)
    for try await item in list {
        print(item)
    }
    for try await page in list.pages() {
        print("\(page.items.count) items, status \(page.result.statusCode)")
    }
}
```

The cursor you pass to the method is the starting position, and the next cursor of a page resumes the list: pass it as the starting cursor of a new call. The page size and every other parameter, option and header are repeated unchanged on each page request, and each page is an ordinary call with its own retries, timeout, redirects, authentication and redaction. An error on a later page is raised from the read that needed it, after the items of the earlier pages were delivered, and ends the iteration; the SDK never skips a page. A list ends when the next cursor is absent, `nil` or empty, and an empty page with a next cursor continues. A page that returns the cursor that was just sent raises `PaginationException`, a direct child of `OpenAPIException`, after its items were delivered, instead of looping. There is no total limit and no collect-all: use `break` or `prefix`.

How each style ends and resumes: an id list passes the `last_id` or `next_cursor` of each page as the starting cursor of the next request and ends when a declared `has_more` is false. An offset list starts at the offset you pass, sends the offset past the items it received on each next request, and ends on an empty page or when a declared `has_more` is false. A page-number list sends the page you pass, or none, and then asks for the page after each one, and ends on an empty page or when a declared `has_more` is false. A next URL list takes the URL in the body of each page, follows it only within the origin of the client, and ends when the property is absent, `null` or empty. A cursor, offset or page that does not advance raises `PaginationException` as a token cursor does.

A list that is followed by a `Link` header (`rel="next"`, RFC 8288) takes the next URL from the header of each response. A next URL that leaves the scheme, host or port of the client is refused with `PaginationException` and nothing, no credentials either, is sent to it; such a method has no starting cursor, so it cannot resume.

A list whose page body carries the next URL in a property (a next URL list) is followed in the same way as a `Link` list: the URL is taken from the body of each response, a next URL that leaves the scheme, host or port of the client is refused with `PaginationException`, nothing is sent to it, and such a method cannot resume from a saved position.

The generator finds a paged operation by its names and shape. The operation must be a GET with one JSON 2xx response, and it must match exactly one of these styles. A token cursor is one query parameter among `cursor`, `after`, `page_token`, `next_token`, `continuation_token` and `marker`, paired with a next-cursor property among `next_cursor`, `next_page_token`, `next_token`, `next_marker`, `next_continuation_token`, `continuation_token` and `next` of the same type. An id cursor is one query parameter among `starting_after`, `after_id` and `after`, paired with a boolean `has_more` and a string `last_id` or `next_cursor` property. A `Link` list has a `Link` header declared on the response. An offset list has an `offset` query parameter with a `limit`, and a page-number list has a `page` query parameter with one of `per_page`, `page_size`, `size` or `limit`. A next URL list has no cursor parameter and a string property with `format: uri` or `uri-reference`, or one named `next_url`, `next_uri`, `nextlink` or `next_link`, that is optional or nullable. An operation that matches more than one style is ambiguous, and one that is streamed is never paged; either keeps only its plain method, and the generation log names it and says why. The `x-fern-pagination` and `x-speakeasy-pagination` (cursor type) extensions are read as hints. The generator option `paginationOverrides` (a JSON object that maps an operation id to `none` or to `{style, requestParam, responseProperty, itemsProperty, hasMoreProperty}`, where the style is `token`, `link`, `id`, `offset`, `page` or `body`) wins over a hint and over inference, and `pagination=off` switches the feature off.

Pagination covers the token cursor, id cursor, offset, page number, `Link` header and next URL in the body styles. The override option and the vendor hints are as described in the readme.

### Custom HTTP client

To send requests through your own `URLSession`, pass it to `TransportOptions.builder().session(mySession)`. The SDK keeps its timeout, user agent and headers on top and never invalidates the session; combining it with `proxy`, `caCertPath` or `verifySsl(false)` throws a `ConfigurationException`.

### Cancellation

Cancel the Swift `Task` that made the call and the call throws `CancellationError`. A `CancellationToken` set with `TransportOptions.builder().cancellationToken(token)` cancels every call of the client: `token.cancel()` cancels the calls in flight, an open streamed body included, and refuses the later ones before anything is sent, with the same `CancellationError` (the standard library's type, which carries no message). `NetworkTimeoutException` is only for the SDK's own `TransportOptions` timeout.

### Per-call options

`Client(authenticator: authenticator, defaultQueryParams: map)` sets query parameters for every request; one the call sends itself wins.

An operation's options struct also takes `timeout` (milliseconds, greater than zero), `maxRetries` (`0` turns retries off), `headers`, `omitHeaders`, `rawBody`, `rawQuery`, `requestUrl` and `shouldRetry` for that call alone; a `nil` keeps the transport's setting. `rawQuery` appends query text after the encoded query parameters exactly as written, for a parameter the specification does not declare; it may hold only URL query characters and complete percent-encodings, and anything else is refused before the request is sent. Every operation takes an options struct as its last argument, even one with no parameters and no security requirement, so each call can carry them.

### Undocumented fields and endpoints

Send a field the document does not declare with `rawBody` in the per-call options: it is merged into the top level of a JSON object body after the documented properties, and a key with the name of a documented property replaces its value. Send a request to an endpoint the document does not describe with `request` on the client: it goes through the same authentication, retries, hooks, timeout and errors as a documented call and returns the status, headers, raw body and decoded JSON of the response. An absolute URL gets the credential of the client only when its scheme, host and port are those of the base URL; `credentialOrigins` allows other origins for one call.

```swift file
import ZitadelClient

func getLiveWithExtraField(client: Client) async throws {
    let options = GetLiveOptions(rawBody: ["note": AnyCodable("sent although undocumented")])
    try await client.system.getLive(options: options)
}
```

```swift file
import ZitadelClient

func undocumentedCall(client: Client) async throws {
    let query = ["verbose": AnyCodable(true)]
    let result = try await client.request(method: "GET", path: "/status", query: query)
    print(result.statusCode, result.data?.description ?? "no JSON body")
}
```

`rawBody` is a `[String: AnyCodable]`; a Swift dictionary has no order, so the fields are added in key order. A body that is not a JSON object (a form, multipart, binary, array or scalar body) is refused with `ConfigurationException.invalidRequest` before anything is sent. `request` takes the method, the path, the optional `query` (`[String: AnyCodable]`), `headers` (`[String: String]`) and `body` (`AnyCodable`), and a trailing `RequestOptions` with `timeout` and `maxRetries`; it returns `ApiResult<AnyCodable>`, and `data` is `nil` when the response is not JSON.

### Request controls

- **Leave out a default header.** `omitHeaders: ["X-Team"]` in the per-call options sends one call as if neither the configuration nor the transport options held a default header of that name, in any case. A header you set on the call itself, and the credential, are still sent.
- **Call a URL the server returned.** `requestUrl: url` in the per-call options runs an operation against an absolute `http` or `https` URL, such as a saved link or a delta link, and still returns its typed result. The URL takes the place of the base URL, the path and the documented query, so the path and query arguments of that call are not sent. The credential is sent only to the origin (scheme, host and port) of the base URL; your default headers are sent wherever the call goes. On a `...Pages` method the URL is the first page.
- **Build a request without sending it.** Every operation has an `...AsRequest` variant that returns a `BuiltRequest` with `method`, `url`, `headers` and `body`, for a batch or a sender of your own. It holds the credential, so do not log its headers. Nothing is sent, and the call hook is not called.
- **Read any response as a stream.** Every operation that returns a decoded body has a `...WithStreamingResponse` variant that returns a `ByteStream` as soon as the headers arrive, with the body unread and undecoded. Close it when you are done.
- **Name an uploaded file.** `BodySource.ofFile(URL(fileURLWithPath: "scan.pdf")).withFilename("invoice.pdf").withContentType("application/pdf")` sets the filename and the media type of a multipart file part. Without them the part is sent under the name of its field.
- **Number the attempts.** `TransportOptionsBuilder().attemptHeader("X-Attempt-Number")` sends the number of the attempt on every send, `1` for the first, so a server can tell a retry from a first attempt. It is off by default.
- **Compress request bodies.** `TransportOptionsBuilder().compressRequests(true)` sends JSON, form and text bodies gzipped. Streamed and multipart bodies are sent as they are, and a body that a server refuses with 415 is sent once more uncompressed. It is off by default.

### Raw responses, timeouts and the request id

Every operation has a `...WithHTTPInfo` variant that returns an `ApiResult` with the status code, the headers, the raw body and the decoded data; it is the way to read a response header. `timeout` on the transport options is one end-to-end budget in milliseconds for the whole call (default 60000), and a call that exceeds it fails with `NetworkTimeoutException`. `TransportOptionsBuilder().injectRequestID(true)` adds a unique `X-Request-ID` header to every request unless you set your own.

### Cookie parameters

A cookie parameter is sent exactly as you give it when every character is a legal RFC 6265 cookie-octet: printable ASCII except space, double quote, comma, semicolon and backslash. A value with any other character fails with `ConfigurationException.invalidArgument` before any request is sent, so percent-encode such a value first. The SDK never encodes a cookie value for you.

### Closing the client

`client.close()` closes the client, and closing it twice does nothing more. The client is marked closed at once, so a call that starts afterwards fails with `ConfigurationException.invalidState`. A call already in flight finishes, retries included, and the connections the SDK created are released when the last one ends. Streams that are still open are cancelled. The SDK never closes a `URLSession` you supplied.

### Response compression, logging and versioning

A compressed response is decoded for you, and [README.md](README.md) lists the encodings. The SDK logs nothing unless you add the logging hook; the README shows how, and lists the fields it writes. The package follows semantic versioning.

### Hooks and telemetry

Every operation calls one small, optional hook around the call: it can edit the request headers before the request is sent and observe the status or the error afterwards, and it does nothing when no hook is set. Set it with `callHook:` on the client or `.callHook(hook)` on the `ConfigurationBuilder`, and combine several with `CallHooks.chain`.

```swift file
import ZitadelClient

struct SourceHook: CallHook {
    func start(info: CallInfo, headers: inout [String: String]) throws -> (any CallObserver)? {
        headers["X-Source"] = "nightly-job"
        return Watcher()
    }
}

struct Watcher: CallObserver {
    func finish(_ outcome: CallOutcome) throws {
        print("\(outcome.statusCode) \(String(describing: outcome.error))")
    }
}

func hookedClient(authenticator: any Authenticator) throws -> Client {
    try Client(
        authenticator: authenticator,
        callHook: SourceHook()
    )
}
```

`start` runs once per call, after the trace context is injected, with the final header set, and `finish` runs exactly once with the status code (0 when no response arrived), the lower-cased response headers (`nil` when no response arrived) and the error the caller receives, and the `duration`, the time from just after `start` returns to the moment the outcome is known, before `finish` runs, on the client's clock, so the time the hook itself takes is not counted. An error thrown by `start` reaches the caller and nothing is sent; an error thrown by `finish` is swallowed. An observer that implements `retry(_:)` is told of each retry before its wait with a `RetryInfo` (`attempt`, `delay`, `statusCode` and `error`). A header the hook sets is on every send of the call. The README shows a recipe that records a span, a request count and a duration with the OpenTelemetry API.

## API Methods

Each API group is exposed as a typed property on the client (e.g., `client.applications`). API classes have methods that correspond to OpenAPI operations, accepting typed request parameters and returning typed response models.

All API methods are asynchronous; call them with `try await`.

## Models

Models are generated as Swift structs in the `Models` directory.

```swift file
import ZitadelClient

func copyOf(_ model: AddOriginResponse) -> AddOriginResponse {
    model.copy()
}
```

Building a model never validates or throws (an unknown enum string builds no enum); a payload is checked when it is decoded, and an unknown enum string, a missing required property or a `format: uri` that is not an absolute URI throws `SerializationException`. A model is immutable: its properties are `let`. `model.copy(name: "x")` returns a copy with the given properties replaced (pass `.some(nil)` to clear an optional one). A `oneOf` union is built with `Union.fromVariant(value)` and read with `isVariant` and `asVariant`; an operation with several 2xx schemas returns such a union, decoded by the status that arrived.

## Binary / File Uploads

A raw binary request body is a `BodySource` (see Streaming). Multipart file parameters are typed as `BodySource` (`[BodySource]` for a multi-file field), the same type as a raw binary body, and are streamed (see Streaming). A binary response body is returned as a `ByteStream`, an `AsyncSequence` of `Data` (see Streaming).

## Comment Style

Never place a comment on the same line as code. Use block comments (`/* ... */`); doc comments (`///`) are fine.

```good
/* This explains the logic */
let x = 1
```

```bad
// This explains the logic
let x = 1
```
