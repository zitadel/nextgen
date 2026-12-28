# Zitadel NextGen SDK - AI Agent Reference

## Installation

Add the gem to your `Gemfile` and install it with Bundler:

```bash
bundle add zitadel_client
```

## Quick Start

```ruby statements
require 'zitadel_client'

host = ENV.fetch('ZITADEL_NEXT_GEN_BASE_URL')
token = ENV.fetch('ZITADEL_NEXT_GEN_TOKEN')
client = ZitadelClient::Client.with_token(host, token)
begin
  client.system.get_live
ensure
  client.close
end
```

## Authentication

All authentication is handled via `Authenticator` implementations passed to the client constructor.

### Security schemes

- `sessionCookie`: The session cookie issued at session creation or superseding handoff exchange. A browser holds it as `__Host-zitadel_session`, with `Secure`. Over plain http to a loopback host (`localhost`, `127.0.0.1`, `::1`) the server sets it as `zitadel_session` instead, without `Secure` or the prefix, so that Safari keeps it, and accepts that name there too; `__Host-zitadel_session` takes precedence. A program sends `__Host-zitadel_session` over any transport. A missing or invalid cookie yields `401` with code `auth.unauthorized` and the message `Missing or invalid session token.` Cross-site request forgery (CSRF) protection: a state-changing request that this cookie authenticates must come from the same origin. A cross-site browser request is refused with `403` and code `auth.csrf_invalid`. Every such request must also send the session's token from `GET /sessions/me/csrf` in the `X-Zitadel-CSRF` header, or it answers the same `403`. The only exceptions are the `POST …/query` reads and `POST /invitations/lookup`, which need no token. Safe methods (`GET`) are not checked. A request a project secret authenticates is not affected.

### Bearer Token

```ruby statements
require 'zitadel_client'

authenticator = ZitadelClient::Auth::BearerAuthenticator.new('https://api.example.com', 'your-token')
client = ZitadelClient::Client.new(authenticator)
```

### API Key

```ruby statements
require 'zitadel_client'

authenticator = ZitadelClient::Auth::ApiKeyAuthenticator.new(
  'https://api.example.com', 'key-name', 'key-value', ZitadelClient::Auth::ApiKeyLocation::HEADER)
client = ZitadelClient::Client.new(authenticator)
```

### OAuth2 Client Credentials

```ruby statements
require 'zitadel_client'

authenticator = ZitadelClient::Auth::OAuth::OAuth2ClientCredentialsAuthenticator.new(
  'https://api.example.com', 'client-id', 'client-secret', 'https://auth.example.com/token', ['read'])
client = ZitadelClient::Client.new(authenticator)
```

### OAuth2 Authorization Code

```ruby statements
require 'zitadel_client'

authenticator = ZitadelClient::Auth::OAuth::OAuth2AuthorizationCodeAuthenticator.new(
  'https://api.example.com', 'client-id', 'client-secret',
  'https://auth.example.com/authorize', 'https://auth.example.com/token',
  'https://app.example.com/callback', ['read'])
client = ZitadelClient::Client.new(authenticator)
```

`build_authorization_url` adds a PKCE `S256` challenge (RFC 7636); the authenticator keeps its 43-character verifier and `exchange_code` sends it as `code_verifier`.

### Credentials per security scheme

`Client.new` takes one optional credential for each security scheme of the API, named after the scheme: `oauth2:`, `session_cookie:`. Each operation uses the credential of the first scheme in its own security requirement that you configured; there is no per-call override. An optional `authenticator` (the first argument) serves any operation no scheme credential matches, and an operation that declares no security sends no credential of its own. The client is refused, with an `ArgumentError`, when it gets no credential at all.

```ruby file
require 'zitadel_client'

# credential is the Auth::Authenticator you built for that scheme
def client_with_scheme_credential(credential)
  ZitadelClient::Client.new(nil, nil, oauth2: credential)
end
```

### Credentials from the environment

A credential you leave out is read, once, when the authenticator is built, from the environment variable of its security scheme; an empty variable counts as unset. The value you pass wins, and a Bearer token falls back to `token_provider:` (called for every request) when neither is set. A credential still missing raises `ArgumentError` before the client is built.

| Security scheme | Credential | Environment variable |
|---|---|---|
| `oauth2` | `CLIENT_ID` | `ZITADEL_NEXT_GEN_CLIENT_ID` |
| `oauth2` | `CLIENT_SECRET` | `ZITADEL_NEXT_GEN_CLIENT_SECRET` |
| `oauth2` | `REDIRECT_URI` | `ZITADEL_NEXT_GEN_REDIRECT_URI` |
| `sessionCookie` | `API_KEY` | `ZITADEL_NEXT_GEN_API_KEY` |

```ruby statements
require 'zitadel_client'

authenticator = ZitadelClient::Auth::BearerAuthenticator.new('https://api.example.com')
client = ZitadelClient::Client.new(authenticator)
```

### OAuth2 token lifecycle

#### Async authentication

OAuth2 authenticators resolve the access token by making an HTTP call to the token endpoint, which happens before the request carrying it is sent.

#### Refresh tokens

When an OAuth2 grant (Authorization Code, Password, or OpenID Connect) returns a `refresh_token` alongside the access token, the generated `OAuth2TokenManager` will automatically use `grant_type=refresh_token` to obtain a fresh access token when the cached one expires. If the refresh attempt fails (for example because the refresh token itself has been revoked or has expired), the token manager falls back to re-running the original grant. Client Credentials never receives a refresh token; that flow always re-runs the client-credentials grant.

#### Expired tokens

When an OAuth2 or OpenID Connect call is answered with 401, the cached access token is dropped (the refresh token is kept) and the request is sent once more with fresh headers. A second 401 is reported as `UnauthorizedException`. A single-use body, or a multipart body with a single-use file part, is not sent again. API key, basic and bearer authenticators never send a request again unless a challenge callback gives new credentials, and a call that carries its own `Authorization` header is never sent again. The README shows step-up authentication and CIBA with such a callback.

#### PKCE

The authorization code and OpenID Connect flows use PKCE with S256 (RFC 7636). `build_authorization_url` adds the `code_challenge` to the URL and keeps the matching verifier in the authenticator, and `exchange_code` sends it as `code_verifier`. Build the URL and exchange the code on the same authenticator.

#### Token caching

The token manager caches the access token in memory and refreshes it before its declared expiry, by one safety margin of `60` seconds or half of the token's lifetime, whichever is smaller. The margin avoids a race where a token returned by `/token` could be rejected by the API moments later because the clocks of the two services drift. A token valid for 60 seconds is therefore reused for 30 seconds. A token response without `expires_in` is cached until the API answers 401 or the token is invalidated.

#### Saving and revoking a token

An OAuth2 or OpenID Connect authenticator keeps its token in memory. To use it again in a later process, save the token that `token_listener=` hands you after every grant and refresh, and give it to `restore_token` before the first call. `token_params=` adds parameters such as `audience` to every token request. `revoke_token` ends the token at the revocation URL of the server (RFC 7009) and forgets it, for a sign-out. The URL is the argument of the call, or else the one set with `revocation_url=`, which starts as the `x-revocation-url` of the security scheme; with neither, the call fails and nothing is sent. A refused revocation keeps the token, so the call can be repeated.

#### Client authentication method

OAuth2 clients can transmit their `client_id` and `client_secret` to the token endpoint two ways (RFC 6749 §2.3.1):

- `ClientAuthMethod::BODY` (default) sends them as `application/x-www-form-urlencoded` parameters in the request body.
- `ClientAuthMethod::BASIC` sends them as an HTTP Basic `Authorization` header.

Override the default if your authorization server only accepts one form:

```ruby statements
require 'zitadel_client'

authenticator = ZitadelClient::Auth::OAuth::OAuth2ClientCredentialsAuthenticator.new(
  'https://api.example.com', 'client-id', 'client-secret', 'https://auth.example.com/token', ['read'],
  client_auth_method: ZitadelClient::Auth::OAuth::ClientAuthMethod::BASIC)
```

## Servers

If the OpenAPI spec defines multiple servers, the generated `ZitadelClient::Servers` module exposes each as a `ServerConfiguration` constant (e.g., `SERVER_0`, `SERVER_1`, ...) plus an `ALL` array. A server the spec gives a name is also found by that name with `Servers.by_name('name')`, which fails with `ArgumentError` when no server has the name. Pass the desired server's URL to the client:

```ruby statements
require 'zitadel_client'

client = ZitadelClient::Client.with_token(ZitadelClient::Servers::SERVER_0.url, 'your-token')
```

## Testing

The `Authenticator` interface is the seam for tests: substitute a fake authenticator that returns a known header map, and assert your code calls the API the way you expect.

```ruby statements
require 'zitadel_client'

fake_authenticator = Class.new do
  def host = 'https://api.example.com'
  def auth_headers = { 'Authorization' => 'Bearer test-token' }
  def query_params = {}
  def cookie_params = {}
end.new

client = ZitadelClient::Client.new(fake_authenticator)
```

## Error Handling

Every error the SDK raises derives from `::ZitadelClient::Errors::OpenAPIException`, so one `rescue ::ZitadelClient::Errors::OpenAPIException` catches them all. An HTTP failure is an `ApiException`; a body that cannot be encoded or decoded is a `SerializationException`; an OAuth2 token request that failed or answered unusably is an `OAuth2ServerException` or `OAuth2TokenException`. The error hierarchy is:

- `::ZitadelClient::Errors::OpenAPIException` (root)
  - `ApiException` (an HTTP response or a transport failure)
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
    - `ResponseTooLargeException` (a buffered body passed `max_response_bytes`)
  - `SerializationException` (a request or response body could not be encoded or decoded)
  - `OAuth2ServerException` (the token endpoint answered with an error status)
  - `OAuth2TokenException` (the token response was unusable)

```ruby file
require 'zitadel_client'

def get_application_or_report(client, project_id, application_id)
  client.applications.get_application(project_id, application_id)
rescue ZitadelClient::Errors::NotFoundException => e
  puts "Not found: #{e.message}"
rescue ZitadelClient::Errors::ClientException => e
  puts "Client error #{e.status_code}: #{e.message}"
rescue ZitadelClient::Errors::ServerException => e
  puts "Server error: #{e.message}"
rescue ZitadelClient::Errors::ApiException => e
  puts "API error: #{e.message}"
rescue ZitadelClient::Errors::SerializationException => e
  puts "Serialization error: #{e.message}"
rescue ::ZitadelClient::Errors::OpenAPIException => e
  puts "SDK error: #{e.message}"
end
```

## Configuration

### Custom Transport Options

```ruby file
require 'zitadel_client'

def client_with_transport(authenticator)
  transport = ZitadelClient::TransportOptions.builder
    .proxy('http://proxy:3128')
    .timeout(5000)
    .build

  ZitadelClient::Client.new(authenticator, transport)
end
```

### Retries

`max_retries` (default `2`; `0` disables) sets how many times a failed request is sent again: after a network error before any response, and after a `408`, `409`, `429` or `5xx` (not `501`) status. The wait is 0.5 seconds doubling to 8 with up to 25% jitter, or the `Retry-After` header (at most 60 seconds). Retries never extend the `timeout` budget, a TLS failure is not retried, and a single-use `BodySource`, or a multipart body with a single-use file part, is never sent twice. `should_retry` in the per-call options is given each failed attempt and the decision of the SDK, and its answer decides for that call. An operation whose document sets `x-fern-retries` with `disabled: true` is sent once.

```ruby statements
require 'zitadel_client'

transport = ZitadelClient::TransportOptions.builder.max_retries(0).build
```

`TransportOptions.builder.idempotency_header('Idempotency-Key')` (off by default) adds one generated key to every call whose method is not GET, HEAD, OPTIONS or TRACE; every retry of the call sends the same value, and a key you send yourself is kept.

The `clock:` keyword of the client's `new` injects the clock the SDK reads time from and waits on: an object that responds to `now`, `monotonic` and `sleep(seconds)` (by default `SystemClock`). It supplies the time for token expiry, `Retry-After` dates and call deadlines, and the waits for retries and reconnects. A test passes a clock it moves forward itself, so nothing waits in real time. `TransportOptions.builder.jitter(false)` turns off the random jitter on retry waits, which is on by default, so each wait is exactly the computed delay.

`TransportOptions.builder.content_decoder(name, decoder)` registers a response decoder for a `Content-Encoding` the SDK has no codec for: on a buffered call the name is advertised in `Accept-Encoding` after the built-in codecs and a body sent with it is decoded through the decoder, a function from the encoded body bytes to the decoded bytes.

`TransportOptions.builder.max_response_bytes(n)` bounds a buffered response body to `n` bytes (off by default): a body that passes it, on the wire or once decompressed, fails with `ResponseTooLargeException` and is never retried. A streamed response is not bounded by it.

### Streaming

An operation whose success response is binary (an octet stream, an image, `type: string, format: binary`) returns a `ByteStream` instead of the whole body in memory, so a large download never has to fit in memory. The call returns as soon as the response headers arrive, and the body is read as you consume it. A `ByteStream` has the status code, the response headers (a `ResponseHeaders`) and an idempotent `close` that aborts the connection instead of draining it, so close it when you stop early (`ensure`). `read_all` reads the rest into memory and leaves the stream closed.

The call `timeout` covers the wait for the response headers and stops there. `idle_timeout` (in `TransportOptions`, default 60 seconds, `0` or `nil` disables it) bounds the gap between two reads of the body and raises `NetworkTimeoutException`. Retries, redirects, token refresh and the error contract apply up to the headers exactly as for a buffered call; a request is never retried after the first body byte, and a non-2xx status raises the usual typed error with its body read up to 64 KiB and never returns a stream. A connection reset, or a body that ends before its declared `Content-Length`, raises `StreamException`, a `NetworkException` with status 0. `client.close` cancels the streams that are still open, and their next read raises the closed-client error. A custom transport that does not implement `send_streaming` fails a stream call with `NotImplementedException` naming it, and its buffered calls keep working.

An operation whose request body is raw binary (`type: string, format: binary`) takes a `BodySource` instead of buffering the bytes, so a large upload never has to fit in memory. A `BodySource` is replayable, made with `BodySource.of(bytes)`, `BodySource.of_file(path)` or `BodySource.from_factory(factory)` (a factory that opens a fresh stream each time), or single use, made with `BodySource.once(stream)`. The body is sent as it is read: a known length (bytes, a file, or a length you pass) goes out as `Content-Length` and an unknown length is sent chunked. A replayable body is read again for a retry after a 5xx, a 429 or a network error and for a 307 or 308 redirect. A single-use body is never retried, so the original error is raised unchanged, and a 307 or 308 is refused with `Refusing to replay a streamed request body`; it is never buffered to make a replay possible. The SDK never closes a stream you pass to `once` and closes the streams it opens itself from a file or a factory. It is replayed for a retry or a redirect only when every file part is replayable, and a single-use file part makes the whole body single use, under the same rules as above. A 401 that refreshes the token follows the same rule, and an event stream request with a single-use body is never reconnected. A multipart file part is a `BodySource` too, and it is streamed: the parts are sent in order and each file part is read from its source as the body is sent, never held whole in memory, with `Content-Length` when every part's length is known and chunked otherwise. A multipart body is sent again for a retry, a redirect or a token refresh only when every file part is replayable.

An operation whose success response is JSON Lines (`application/x-ndjson`, `application/jsonl`, `application/jsonlines`), a JSON text sequence (`application/json-seq`, or a `+json-seq` type such as `application/geo+json-seq`) or server-sent events (`text/event-stream`) has no buffered method. It has a `<operation>_stream` method that takes the operation's parameters, its options object and a trailing `StreamOptions`, and returns a `JsonLinesStream` of the schema type or an `SseStream` of `ServerSentEvent` (`id`, `event`, `data`, `retry` and the raw `data` text; the `data` is decoded as the schema of the payload, or is a string). Iterate it, and close it when you stop early. A JSON Lines line or JSON sequence record that does not decode or is `null`, and a line or event longer than `max_event_bytes` (1 MiB), raise `SerializationException` and end the stream. A JSON sequence record starts with the RS byte (0x1E) and may span lines; a body with no RS byte is an error naming record 1.

An event stream reconnects when the connection ends, fails or stays silent for the idle timeout: it asks again with fresh headers and `Last-Event-ID`, waits the server's `retry` value or `reconnect_delay` (1 second, doubling to 30 seconds with jitter), and raises the last failure after `max_reconnects` failures in a row without an event (5; 0 for a request with a body; `-1` is unlimited). It never reconnects after a 204, a status other than 408, 429 and 5xx, a response that is not `text/event-stream`, a cancellation or `client.close`. An event named `error` raises `ApiException` with the response status and the data as its body, and a comment line such as a heartbeat counts as activity for the idle timeout. The generator option `sseTerminator` names a data value (such as `[DONE]`) that ends the stream and is not delivered. `StreamOptions` also takes `idle_timeout` and `last_event_id`.

### Pagination

An operation that returns a list one page at a time has a `<operation>_pages` method next to its plain method. It takes the same parameters in the same order and returns a `Paginator`, an `Enumerable` of the item type. The method sends no request: the first request goes out when you first read an item or a page, and each next request goes out only when you ask for more, so stopping early sends nothing further and leaves nothing to close. Iterate the paginator for the items, call `items` for an `Enumerator` of items, or call `pages` for an `Enumerator` of `Page` values with `items`, `next_cursor` and `result`, the same `ApiResult` that the `_with_http_info` variant returns, so the status and headers stay reachable. Iterating again starts again from the starting position.

```ruby file
require 'zitadel_client'

def read_everything(client, project_id, options)
  list = client.branding.list_branding_pages(project_id, options)
  list.each { |item| puts item }
  list.pages.each { |page| puts "#{page.items.size} items, status #{page.result.status_code}" }
end
```

The cursor you pass to the method is the starting position, and the next cursor of a page resumes the list: pass it as the starting cursor of a new call. The page size and every other parameter, option and header are repeated unchanged on each page request, and each page is an ordinary call with its own retries, timeout, redirects, authentication and redaction. An error on a later page is raised from the read that needed it, after the items of the earlier pages were delivered, and ends the iteration; the SDK never skips a page. A list ends when the next cursor is absent, `nil` or empty, and an empty page with a next cursor continues. A page that returns the cursor that was just sent raises `PaginationException`, a direct child of `OpenAPIException`, after its items were delivered, instead of looping. There is no total limit and no collect-all: use `first(n)`.

How each style ends and resumes: an id list passes the `last_id` or `next_cursor` of each page as the starting cursor of the next request and ends when a declared `has_more` is false. An offset list starts at the offset you pass, sends the offset past the items it received on each next request, and ends on an empty page or when a declared `has_more` is false. A page-number list sends the page you pass, or none, and then asks for the page after each one, and ends on an empty page or when a declared `has_more` is false. A next URL list takes the URL in the body of each page, follows it only within the origin of the client, and ends when the property is absent, `null` or empty. A cursor, offset or page that does not advance raises `PaginationException` as a token cursor does.

A list that is followed by a `Link` header (`rel="next"`, RFC 8288) takes the next URL from the header of each response. A next URL that leaves the scheme, host or port of the client is refused with `PaginationException` and nothing, no credentials either, is sent to it; such a method has no starting cursor, so it cannot resume.

A list whose page body carries the next URL in a property (a next URL list) is followed in the same way as a `Link` list: the URL is taken from the body of each response, a next URL that leaves the scheme, host or port of the client is refused with `PaginationException`, nothing is sent to it, and such a method cannot resume from a saved position.

The generator finds a paged operation by its names and shape. The operation must be a GET with one JSON 2xx response, and it must match exactly one of these styles. A token cursor is one query parameter among `cursor`, `after`, `page_token`, `next_token`, `continuation_token` and `marker`, paired with a next-cursor property among `next_cursor`, `next_page_token`, `next_token`, `next_marker`, `next_continuation_token`, `continuation_token` and `next` of the same type. An id cursor is one query parameter among `starting_after`, `after_id` and `after`, paired with a boolean `has_more` and a string `last_id` or `next_cursor` property. A `Link` list has a `Link` header declared on the response. An offset list has an `offset` query parameter with a `limit`, and a page-number list has a `page` query parameter with one of `per_page`, `page_size`, `size` or `limit`. A next URL list has no cursor parameter and a string property with `format: uri` or `uri-reference`, or one named `next_url`, `next_uri`, `nextlink` or `next_link`, that is optional or nullable. An operation that matches more than one style is ambiguous, and one that is streamed is never paged; either keeps only its plain method, and the generation log names it and says why. The `x-fern-pagination` and `x-speakeasy-pagination` (cursor type) extensions are read as hints. The generator option `paginationOverrides` (a JSON object that maps an operation id to `none` or to `{style, requestParam, responseProperty, itemsProperty, hasMoreProperty}`, where the style is `token`, `link`, `id`, `offset`, `page` or `body`) wins over a hint and over inference, and `pagination=off` switches the feature off.

### Custom HTTP client

Supply your own `Faraday::Connection` to control the adapter or middleware. The SDK still applies its timeouts, user agent, redirect policy and query encoding on top, and never closes a connection you supplied. The SDK's own connection keeps up to 100 sockets alive between calls through `faraday-net_http_persistent`, closing each after 5 seconds idle. A connection you supply can use any Faraday adapter, and its pool is yours to manage. Combining it with `proxy`, `ca_cert_path` or `verify_ssl(false)` raises `ArgumentError`; configure those on the connection instead.

```ruby file
require 'zitadel_client'

def client_with_connection(authenticator)
  connection = Faraday.new { |f| f.adapter :net_http }
  transport = ZitadelClient::TransportOptions.builder.connection(connection).build

  ZitadelClient::Client.new(authenticator, transport)
end
```

### Cancellation

Ruby's native mechanisms (`Timeout`, raising into or killing the thread) cancel a call. A `CancellationToken` set with `TransportOptions.builder.cancellation_token(token)` cancels every call of the client: `token.cancel` aborts the calls in flight and refuses the later ones with `Errors::CancelledException` ("The call was cancelled"). It covers a streamed body for its whole life: cancelling it while the body is open aborts the connection, and the next read raises the same error.

### Per-call options

`Client.new(authenticator, default_query_params: params)` sets query parameters for every request; one the call sends itself wins.

Every operation takes an optional Options object whose `timeout` (milliseconds), `headers`, `max_retries`, `raw_query`, `raw_body`, `omit_headers`, `request_url` and `should_retry` apply to that call alone; a member left `nil` keeps the client's value. `raw_query` appends query text after the encoded query parameters exactly as written, for a parameter the specification does not declare; it may hold only URL query characters and complete percent-encodings, and anything else is refused before the request is sent. An operation with no query, header, form or cookie parameter and no security still has one, carrying only these eight members.

```ruby file
require 'zitadel_client'

def get_live_within_two_seconds(client)
  options = ZitadelClient::Api::Options::GetLiveOptions.new(timeout: 2_000, max_retries: 0)
  client.system.get_live(options)
end
```

### Undocumented fields and endpoints

Send a field the document does not declare with `raw_body` in the per-call options: it is merged into the top level of a JSON object body after the documented properties, and a key with the name of a documented property replaces its value. Send a request to an endpoint the document does not describe with `request` on the client: it goes through the same authentication, retries, hooks, timeout and errors as a documented call and returns the status, headers, raw body and decoded JSON of the response. An absolute URL gets the credential of the client only when its scheme, host and port are those of the base URL; `credential_origins` allows other origins for one call.

```ruby file
require 'zitadel_client'

def get_live_with_raw_body(client)
  options = ZitadelClient::Api::Options::GetLiveOptions.new(raw_body: { 'nickname' => 'Rex' })
  client.system.get_live(options)
end
```

```ruby statements
require 'zitadel_client'

client = ZitadelClient::Client.with_token('https://api.example.com', 'token')
options = ZitadelClient::RequestOptions.new(timeout: 5_000, max_retries: 1)
result = client.request('POST', '/items', { 'dry_run' => true }, { 'X-Tenant' => 'a' }, { 'name' => 'Rex' }, options)
puts result.data
```

### Request controls

- **Leave out a default header.** `omit_headers: ['X-Team']` in the per-call options sends one call as if neither the configuration nor the transport options held a default header of that name, in any case. A header you set on the call itself, and the credential, are still sent.
- **Call a URL the server returned.** `request_url: url` in the per-call options runs an operation against an absolute `http` or `https` URL, such as a saved link or a delta link, and still returns its typed result. The URL takes the place of the base URL, the path and the documented query, so the path and query arguments of that call are not sent. The credential is sent only to the origin (scheme, host and port) of the base URL; your default headers are sent wherever the call goes. On a `..._pages` method the URL is the first page.
- **Build a request without sending it.** Every operation has an `..._as_request` variant that returns a `BuiltRequest` with `method`, `url`, `headers` and `body`, for a batch or a sender of your own. It holds the credential, so do not log its headers. Nothing is sent, and the call hook is not called.
- **Read any response as a stream.** Every operation that returns a decoded body has a `..._with_streaming_response` variant that returns a `ByteStream` as soon as the headers arrive, with the body unread and undecoded. Close it when you are done.
- **Name an uploaded file.** `BodySource.of_file('scan.pdf').with_filename('invoice.pdf').with_content_type('application/pdf')` sets the filename and the media type of a multipart file part. Without them the part is sent under the name of its field.
- **Number the attempts.** `TransportOptions.builder.attempt_header('X-Attempt-Number')` sends the number of the attempt on every send, `1` for the first, so a server can tell a retry from a first attempt. It is off by default.
- **Compress request bodies.** `TransportOptions.builder.compress_requests(true)` sends JSON, form and text bodies gzipped. Streamed and multipart bodies are sent as they are, and a body that a server refuses with 415 is sent once more uncompressed. It is off by default.

### Raw responses, timeouts and the request id

Every operation has a `..._with_http_info` variant that returns an `ApiResult` with the status code, the headers, the raw body and the decoded data; it is the way to read a response header. `timeout` on the transport options is one end-to-end budget in milliseconds for the whole call (default 60000), and a call that exceeds it fails with `NetworkTimeoutException`. `TransportOptions.builder.inject_request_id(true)` adds a unique `X-Request-ID` header to every request unless you set your own.

### Cookie parameters

A cookie parameter is sent exactly as you give it when every character is a legal RFC 6265 cookie-octet: printable ASCII except space, double quote, comma, semicolon and backslash. A value with any other character fails with `ArgumentError` before any request is sent, so percent-encode such a value first. The SDK never encodes a cookie value for you.

### Closing the client

`client.close` closes the client, and closing it twice does nothing more. The client is marked closed at once, so a call that starts afterwards fails with `RuntimeError`. A call already in flight finishes, retries included, and the connections the SDK created are released when the last one ends. Streams that are still open are cancelled. The SDK never closes a `Faraday::Connection` you supplied.

### Response compression, logging and versioning

A compressed response is decoded for you, and [README.md](README.md) lists the encodings. The SDK logs nothing unless you add the logging hook; the README shows how, and lists the fields it writes. The package follows semantic versioning.

### Hooks and telemetry

Every operation calls one small, optional hook around the call. The hook can edit the request headers before the request is sent and observe the status or the error afterwards, and without a hook set the call does nothing extra.

A hook is any object that responds to `start(info, headers)` and returns an observer that responds to `finish(outcome)`, or `nil`. `info` is a `CallInfo` (`operation_id`, `http_method`, `url_template`, `url`, `server_address` and `clock`, the clock the client was built with), `headers` is the final mutable request header Hash and `outcome` is a `CallOutcome` (`status_code`, `headers`, `error` and `duration`, the time from the start of the call to its end, on the client's clock). `start` runs once per call, `finish` exactly once on every way the call can end, an error raised by `start` reaches the caller and an error raised by `finish` is swallowed. An observer that responds to `retry(info)` is told of each retry before its wait with a `RetryInfo` (`attempt`, `delay`, `status_code` and `error`). `CallHook.chain(first, second)` runs several hooks in order.

```ruby statements
require 'zitadel_client'

tenant_hook = Class.new do
  def start(_info, headers)
    headers['X-Tenant'] = 'a'
    nil
  end
end.new

client = ZitadelClient::Client.with_token('https://api.example.com', 'token', call_hook: tenant_hook)
```

For OpenTelemetry the SDK ships no adapter, and the README shows a `TelemetryCallHook` recipe that records one span, one request count and one duration per call.

## API Methods

Each API group is exposed as a typed attribute on the client (e.g., `client.applications`). API classes have methods that correspond to OpenAPI operations, accepting typed request parameters and returning typed response models. Every operation also has a `<operation>_with_http_info` variant that returns an `ApiResult` carrying `status_code`, `headers` (frozen `ResponseHeaders`, names lower-cased) and the typed `data`.

## Models

Models are generated as Ruby classes under the `ZitadelClient::Models` namespace; a model is copied with a changed attribute through `with`.

```ruby statements
require 'zitadel_client'

def with_same_pattern(model, other)
  model.with(pattern: other.pattern)
end
```

Required attributes must be passed to `new`; a missing one raises `Dry::Struct::Error`.

## Binary / File Uploads

A raw binary request body is a `BodySource` (see Streaming). Multipart file parameters are typed as `BodySource` (`Array<BodySource>` for a multi-file field), the same type as a raw binary body, and are streamed (see Streaming). A binary response body is returned as a `ByteStream`, which responds to `read`, `each`, `read_all` and `close` (see Streaming).

## Comment Style

Never place a comment on the same line as code. Use `#` comments.

```good
# This explains the logic
x = 1
```

```bad
x = 1  # This explains the logic
```
