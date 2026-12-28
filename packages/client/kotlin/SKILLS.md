# Zitadel NextGen SDK - AI Agent Reference

## Installation

Add to your `build.gradle.kts`:

```kts
implementation("com.zitadel:zitadel-client:0.0.1")
```

Or with Maven:

```xml
<dependency>
    <groupId>com.zitadel</groupId>
    <artifactId>zitadel-client</artifactId>
    <version>0.0.1</version>
</dependency>
```

## Quick Start

```kotlin statements
import com.zitadel.client.Client
import kotlinx.coroutines.runBlocking

val host = System.getenv("ZITADEL_NEXT_GEN_BASE_URL") ?: error("ZITADEL_NEXT_GEN_BASE_URL is not set")
val token = System.getenv("ZITADEL_NEXT_GEN_TOKEN") ?: error("ZITADEL_NEXT_GEN_TOKEN is not set")
Client.withToken(host, token).use { client ->
    runBlocking { client.system.getLive() }
}
```

## Authentication

All authentication is handled via `Authenticator` implementations passed to the client constructor.

### Security schemes

- `sessionCookie`: The session cookie issued at session creation or superseding handoff exchange. A browser holds it as `__Host-zitadel_session`, with `Secure`. Over plain http to a loopback host (`localhost`, `127.0.0.1`, `::1`) the server sets it as `zitadel_session` instead, without `Secure` or the prefix, so that Safari keeps it, and accepts that name there too; `__Host-zitadel_session` takes precedence. A program sends `__Host-zitadel_session` over any transport. A missing or invalid cookie yields `401` with code `auth.unauthorized` and the message `Missing or invalid session token.` Cross-site request forgery (CSRF) protection: a state-changing request that this cookie authenticates must come from the same origin. A cross-site browser request is refused with `403` and code `auth.csrf_invalid`. Every such request must also send the session's token from `GET /sessions/me/csrf` in the `X-Zitadel-CSRF` header, or it answers the same `403`. The only exceptions are the `POST …/query` reads and `POST /invitations/lookup`, which need no token. Safe methods (`GET`) are not checked. A request a project secret authenticates is not affected.

### Bearer Token

```kotlin statements
import com.zitadel.client.Client
import com.zitadel.client.auth.BearerAuthenticator

val authenticator = BearerAuthenticator("https://api.example.com", "your-token")
val client = Client(authenticator)
```

A credential you pass wins; when you pass none, the authenticator reads `ZITADEL_NEXT_GEN_TOKEN` (Basic auth: `ZITADEL_NEXT_GEN_USERNAME` and `ZITADEL_NEXT_GEN_PASSWORD`, API key: `ZITADEL_NEXT_GEN_API_KEY`) once, when it is built, and an empty value counts as unset. A missing credential fails right there with an `IllegalArgumentException` naming the variable. A token that rotates takes `BearerAuthenticator(host, tokenProvider = { currentToken() })`, called on every request (`ApiKeyAuthenticator` has `apiKeyProvider`); a provider is used only when no argument and no environment variable is set.

The authenticator generated for a security scheme reads its own variable instead:

- `ZITADEL_NEXT_GEN_CLIENT_ID`: the `clientId` of the `oauth2` scheme
- `ZITADEL_NEXT_GEN_CLIENT_SECRET`: the `clientSecret` of the `oauth2` scheme
- `ZITADEL_NEXT_GEN_REDIRECT_URI`: the `redirectUri` of the `oauth2` scheme
- `ZITADEL_NEXT_GEN_API_KEY`: the `apiKey` of the `sessionCookie` scheme

### API Key

```kotlin statements
import com.zitadel.client.Client
import com.zitadel.client.auth.ApiKeyAuthenticator
import com.zitadel.client.auth.ApiKeyLocation

val authenticator = ApiKeyAuthenticator("https://api.example.com", "key-name", "key-value", ApiKeyLocation.HEADER)
val client = Client(authenticator)
```

### OAuth2 Client Credentials

```kotlin statements
import com.zitadel.client.Client
import com.zitadel.client.auth.oauth.OAuth2ClientCredentialsAuthenticator

val authenticator = OAuth2ClientCredentialsAuthenticator(
    "https://api.example.com", "client-id", "client-secret",
    "https://auth.example.com/token", listOf())
val client = Client(authenticator)
```

### OAuth2 Authorization Code

```kotlin statements
import com.zitadel.client.Client
import com.zitadel.client.auth.oauth.OAuth2AuthorizationCodeAuthenticator
import kotlinx.coroutines.runBlocking

val authenticator = OAuth2AuthorizationCodeAuthenticator(
    "https://api.example.com", "client-id", "client-secret",
    "https://auth.example.com/authorize", "https://auth.example.com/token",
    "https://app.example.com/callback", listOf())
val client = Client(authenticator)
runBlocking { authenticator.exchangeCode("authorization-code") }
```

### Credentials per security scheme

`Client(host, <scheme> = credential, transportOptions)` takes one optional credential for each security scheme of the API, named after the scheme: `oauth2`, `sessionCookie`. Each operation uses the credential of the first scheme its spec lists that you passed; a call cannot pick another scheme, so an options object has no authenticator. An operation none of whose schemes you passed a credential for uses the authenticator of `Client(authenticator)` if you gave one and is otherwise sent without a credential, and an operation declared with no security never sends one.

```kotlin statements
import com.zitadel.client.Client
import com.zitadel.client.auth.oauth.Oauth2SchemeClientCredentialsAuthenticator

/* The credential of the scheme comes from the environment. */
val client = Client("https://api.example.com", oauth2 = Oauth2SchemeClientCredentialsAuthenticator("https://api.example.com"))
```

### Credentials from the environment

A credential you pass to an authenticator always wins. When you pass none, the
authenticator reads an environment variable once, when it is built, and an empty
value counts as not set. `BearerAuthenticator` reads `ZITADEL_NEXT_GEN_TOKEN`,
`ApiKeyAuthenticator` reads `ZITADEL_NEXT_GEN_API_KEY`, and `BasicAuthenticator` reads
`ZITADEL_NEXT_GEN_USERNAME` and `ZITADEL_NEXT_GEN_PASSWORD`. A credential that is neither
passed nor set fails right there with an `IllegalArgumentException` that names the
variable, before any request is made.

The authenticator generated for a security scheme reads the variable of its own
scheme, so two schemes never read each other's secret:

| Variable | Security scheme | Credential |
|---|---|---|
| `ZITADEL_NEXT_GEN_CLIENT_ID` | `oauth2` | `clientId` |
| `ZITADEL_NEXT_GEN_CLIENT_SECRET` | `oauth2` | `clientSecret` |
| `ZITADEL_NEXT_GEN_REDIRECT_URI` | `oauth2` | `redirectUri` |
| `ZITADEL_NEXT_GEN_API_KEY` | `sessionCookie` | `apiKey` |

A Bearer token or an API key that rotates takes a provider as well: the lambda is
called on every request and its result is checked like a static value. The order is
the argument, then the environment variable, then the provider, so a provider is
used only when neither of the other two is set.

```kotlin file
import com.zitadel.client.auth.BearerAuthenticator

fun rotatingAuthenticator(currentToken: suspend () -> String): BearerAuthenticator =
    BearerAuthenticator("https://api.example.com", tokenProvider = currentToken)
```

### OAuth2 token lifecycle

#### Async authentication

OAuth2 authenticators resolve the access token by making an HTTP call to the token endpoint, which happens before the request carrying it is sent.

#### Refresh tokens

When an OAuth2 grant (Authorization Code, Password, or OpenID Connect) returns a `refresh_token` alongside the access token, the generated `OAuth2TokenManager` will automatically use `grant_type=refresh_token` to obtain a fresh access token when the cached one expires. If the refresh attempt fails (for example because the refresh token itself has been revoked or has expired), the token manager falls back to re-running the original grant. Client Credentials never receives a refresh token; that flow always re-runs the client-credentials grant.

#### Expired tokens

When an OAuth2 or OpenID Connect call is answered with 401, the cached access token is dropped (the refresh token is kept) and the request is sent once more with fresh headers. A second 401 is reported as `UnauthorizedException`. A single-use body, or a multipart body with a single-use file part, is not sent again. API key, basic and bearer authenticators never send a request again unless a challenge callback gives new credentials, and a call that carries its own `Authorization` header is never sent again. The README shows step-up authentication and CIBA with such a callback.

#### PKCE

The authorization code and OpenID Connect flows use PKCE with S256 (RFC 7636). `buildAuthorizationUrl` adds the `code_challenge` to the URL and keeps the matching verifier in the authenticator, and `exchangeCode` sends it as `code_verifier`. Build the URL and exchange the code on the same authenticator.

#### Token caching

The token manager caches the access token in memory and refreshes it before its declared expiry, by one safety margin of `60` seconds or half of the token's lifetime, whichever is smaller. The margin avoids a race where a token returned by `/token` could be rejected by the API moments later because the clocks of the two services drift. A token valid for 60 seconds is therefore reused for 30 seconds. A token response without `expires_in` is cached until the API answers 401 or the token is invalidated.

#### Saving and revoking a token

An OAuth2 or OpenID Connect authenticator keeps its token in memory. To use it again in a later process, save the token that `setTokenListener` hands you after every grant and refresh, and give it to `restoreToken` before the first call. `setTokenParams` adds parameters such as `audience` to every token request. `revokeToken` ends the token at the revocation URL of the server (RFC 7009) and forgets it, for a sign-out. The URL is the argument of the call, or else the one set with `setRevocationUrl`, which starts as the `x-revocation-url` of the security scheme; with neither, the call fails and nothing is sent. A refused revocation keeps the token, so the call can be repeated.

#### Client authentication method

OAuth2 clients can transmit their `client_id` and `client_secret` to the token endpoint two ways (RFC 6749 §2.3.1):

- `ClientAuthMethod.BODY` (default) sends them as `application/x-www-form-urlencoded` parameters in the request body.
- `ClientAuthMethod.BASIC` sends them as an HTTP Basic `Authorization` header.

Override the default if your authorization server only accepts one form:

```kotlin statements
import com.zitadel.client.auth.oauth.ClientAuthMethod
import com.zitadel.client.auth.oauth.OAuth2ClientCredentialsAuthenticator

val authenticator = OAuth2ClientCredentialsAuthenticator(
    "https://api.example.com", "client-id", "client-secret",
    "https://auth.example.com/token", listOf(),
    clientAuthMethod = ClientAuthMethod.BASIC)
```

## Servers

If the OpenAPI spec defines multiple servers, the generated `Servers` object exposes each as a `ServerConfiguration` property (e.g., `Servers.SERVER_0`, `Servers.SERVER_1`, ...) plus a `Servers.ALL` list. A server the spec gives a name is also found by that name with `Servers.byName("name")`, which fails with `IllegalArgumentException` when no server has the name. Pass the desired server's URL to the client:

```kotlin statements
import com.zitadel.client.Client
import com.zitadel.client.Servers

val client = Client.withToken(Servers.SERVER_0.getUrl(), "your-token")
```

## Testing

The `Authenticator` interface is the seam for tests: substitute a fake authenticator that returns a known header map, and assert your code calls the API the way you expect.

```kotlin statements
import com.zitadel.client.Client
import com.zitadel.client.auth.Authenticator

val fake = object : Authenticator {
    override fun getHost() = "https://api.example.com"
    override suspend fun getAuthHeaders() = mapOf("Authorization" to "Bearer test-token")
}

val client = Client(fake)
```

## Error Handling

Every error the SDK raises derives from `OpenAPIException`. Besides the HTTP errors under `ApiException` it has three siblings: `SerializationException` (a body or value that could not be encoded or decoded), `OAuth2ServerException` (the token endpoint answered with an OAuth2 error, with `code`, `description` and `uri`) and `OAuth2TokenException` (a token response that is unusable). The error hierarchy is:

- `OpenAPIException` (root)
  - `SerializationException`
  - `OAuth2ServerException`
  - `OAuth2TokenException`
- `ApiException` (base of the HTTP errors, below `OpenAPIException`)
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

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.errors.ApiException
import com.zitadel.client.errors.ClientException
import com.zitadel.client.errors.NotFoundException
import com.zitadel.client.errors.ServerException
import com.zitadel.client.api.options.GetApplicationOptions

/* Operations are suspend functions, so they must be called from a coroutine. */
suspend fun getApplicationOrReport(client: Client, projectId: String, applicationId: String, options: GetApplicationOptions?) {
    try {
        client.applications.getApplication(projectId, applicationId, options)
    } catch (e: NotFoundException) {
        println("Not found: ${e.message}")
    } catch (e: ClientException) {
        println("Client error ${e.statusCode}: ${e.message}")
    } catch (e: ServerException) {
        println("Server error: ${e.message}")
    } catch (e: ApiException) {
        println("API error: ${e.message}")
    }
}
```

`ApiException` has `requestMethod` and `requestPath` (the path without its query string), shown on a `Request:` line of its string form; both are null on an exception you built yourself. When an operation declares several `2xx` responses with different schemas its result is a union decoded by the status code the server sent.

## Configuration

### Custom Transport Options

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.TransportOptions
import com.zitadel.client.auth.Authenticator

fun clientWithTransport(authenticator: Authenticator): Client {
    val transport = TransportOptions.builder()
        .proxy("http://proxy:3128")
        .timeout(5000L)
        .build()

    return Client(authenticator, transport)
}
```

### Retries

`TransportOptions.builder().maxRetries(n)` sets how many times a failed request is sent again (default 2, `0` disables). A network error before a response and a 408, 409, 429 or 5xx (not 501) answer are retried after 0.5 s doubling to 8 s with up to 25% jitter, or the `Retry-After` header (seconds or HTTP date, capped at 60 s). Retries share the single end-to-end `timeout` and are never extended past it; a timeout is not retried. Each retry rebuilds the request headers, and a request whose body is a single-use `BodySource` is never retried. `shouldRetry` in the per-call options is given each failed attempt and the decision of the SDK, and its answer decides for that call. An operation whose document sets `x-fern-retries` with `disabled: true` is sent once.

`TransportOptions.builder().clock(clock)` injects the clock the SDK reads time from and waits on: a `Clock` (by default `SystemClock`) that supplies the time for token expiry, `Retry-After` dates and call deadlines, and the waits for retries and reconnects. A test passes a clock it moves forward itself, so nothing waits in real time. `CallInfo.clock` is the clock the client was built with, so a call hook that needs the start of a call reads it there. `TransportOptions.builder().jitter(false)` turns off the random jitter on retry waits, which is on by default, so each wait is exactly the computed delay.

`TransportOptions.builder().contentDecoder(name, decoder)` registers a response decoder for a `Content-Encoding` the SDK has no codec for: on a buffered call the name is advertised in `Accept-Encoding` after the built-in codecs and a body sent with it is decoded through the decoder, a function from the encoded body bytes to the decoded bytes.

`TransportOptions.builder().maxResponseBytes(n)` bounds a buffered response body to `n` bytes (off by default): a body that passes it, on the wire or once decompressed, fails with `ResponseTooLargeException` and is never retried. A streamed response is not bounded by it.

### Streaming

An operation whose success response is binary (an octet stream, an image, `type: string, format: binary`) returns a `ByteStream` instead of the whole body in memory, so a large download never has to fit in memory. The call returns as soon as the response headers arrive, and the body is read as you consume it. A `ByteStream` has the status code, the lower-cased headers and an idempotent `close()` that aborts the connection instead of draining it, so close it when you stop early (`use { }`). `readAll()` reads the rest into memory and leaves the stream closed.

The call `timeout` covers the wait for the response headers and stops there. `idleTimeout` (in `TransportOptions`, default 60 seconds, `0` or `null` disables it) bounds the gap between two reads of the body and raises `NetworkTimeoutException`. Retries, redirects, token refresh and the error contract apply up to the headers exactly as for a buffered call; a request is never retried after the first body byte, and a non-2xx status raises the usual typed error with its body read up to 64 KiB and never returns a stream. A connection reset, or a body that ends before its declared `Content-Length`, raises `StreamException`, a `NetworkException` with status 0. `client.close()` cancels the streams that are still open, and their next read raises the closed-client error. A custom transport that does not implement `sendStreaming` fails a stream call with `UnsupportedOperationException` naming it, and its buffered calls keep working.

An operation whose request body is raw binary (`type: string, format: binary`) takes a `BodySource` instead of buffering the bytes, so a large upload never has to fit in memory. A `BodySource` is replayable, made with `BodySource.of(bytes)`, `BodySource.ofFile(path)` or `BodySource.fromSupplier(factory)` (a factory that opens a fresh stream each time), or single use, made with `BodySource.once(stream)`. The body is sent as it is read: a known length (bytes, a file, or a length you pass) goes out as `Content-Length` and an unknown length is sent chunked. A replayable body is read again for a retry after a 5xx, a 429 or a network error and for a 307 or 308 redirect. A single-use body is never retried, so the original error is raised unchanged, and a 307 or 308 is refused with `Refusing to replay a streamed request body`; it is never buffered to make a replay possible. The SDK never closes a stream you pass to `once` and closes the streams it opens itself from a file or a factory. It is replayed for a retry, a 307 or 308 redirect or a 401 token refresh only when every file part is replayable; a single-use part is never retried, and a redirect that needs the body again raises `Refusing to replay a streamed request body`. A 401 that refreshes the token follows the same rule, and an event stream request with a single-use body is never reconnected. A multipart file part is a `BodySource` too, and it is streamed: the parts are sent in order and each file part is read from its source as the body is sent, never held whole in memory, with `Content-Length` when every part's length is known and chunked otherwise. A multipart body is sent again for a retry, a redirect or a token refresh only when every file part is replayable.

An operation whose success response is JSON Lines (`application/x-ndjson`, `application/jsonl`, `application/jsonlines`), a JSON text sequence (`application/json-seq`, or a `+json-seq` type such as `application/geo+json-seq`) or server-sent events (`text/event-stream`) has no buffered method. It has a `<operation>Stream` method that takes the operation's parameters, its options object and a trailing `StreamOptions`, and returns a `JsonLinesStream<T>` of the schema type or an `SseStream<T>` of `ServerSentEvent<T>` (`id`, `event`, `data`, `retry` and the raw `data` text; `T` is the schema of the `data`, or a string). Collect its `items()` (its `events()` for an `SseStream`), and close it when you stop early. A JSON Lines line or JSON sequence record that does not decode or is `null`, and a line or event longer than `maxEventBytes` (1 MiB), raise `SerializationException` and end the stream. A JSON sequence record starts with the RS byte (0x1E) and may span lines; a body with no RS byte is an error naming record 1.

An event stream reconnects when the connection ends, fails or stays silent for the idle timeout: it asks again with fresh headers and `Last-Event-ID`, waits the server's `retry` value or `reconnectDelay` (1 second, doubling to 30 seconds with jitter), and raises the last failure after `maxReconnects` failures in a row without an event (5; 0 for a request with a body; `-1` is unlimited). It never reconnects after a 204, a status other than 408, 429 and 5xx, a response that is not `text/event-stream`, a cancellation or `client.close()`. An event named `error` raises `ApiException` with the response status and the data as its body, and a comment line such as a heartbeat counts as activity for the idle timeout. The generator option `sseTerminator` names a data value (such as `[DONE]`) that ends the stream and is not delivered. `StreamOptions` also takes `idleTimeout` and `lastEventId`.

### Pagination

Pagination covers the token cursor, id cursor, offset, page number, `Link` header and next URL in the body styles. The override option and the vendor hints are as described in the readme.

An operation that returns a list one page at a time has a `<operation>Pages` method next to its plain method. It takes the same parameters in the same order and returns a `Paginator<T, C>`, where `T` is the item type and `C` is the type of the cursor parameter. The method sends no request: the first request goes out when you first read an item or a page, and each next request goes out only when you ask for more, so stopping early sends nothing further and leaves nothing to close. Collect `items()` for a `Flow<T>` of the items, or `pages()` for a `Flow<Page<T, C>>` of `Page<T, C>` values with `items`, `nextCursor` and `result`, the same `ApiResult` that the `WithHttpInfo` variant returns, so the status and headers stay reachable. Collecting again starts again from the starting position.

```kotlin file
import com.zitadel.client.Page
import com.zitadel.client.Paginator
import com.zitadel.client.Client
import com.zitadel.client.model.BrandingRevisionSummary
import com.zitadel.client.api.options.ListBrandingOptions

suspend fun listEverything(client: Client, projectId: String, options: ListBrandingOptions?) {
    val list: Paginator<BrandingRevisionSummary, String> = client.branding.listBrandingPages(projectId, options)
    list.items().collect { item: BrandingRevisionSummary -> println(item) }
    list.pages().collect { page: Page<BrandingRevisionSummary, String> ->
        println("${page.items.size} items, status ${page.result.statusCode}")
    }
}
```

The cursor you pass to the method is the starting position, and the next cursor of a page resumes the list: pass it as the starting cursor of a new call. The page size and every other parameter, option and header are repeated unchanged on each page request, and each page is an ordinary call with its own retries, timeout, redirects, authentication and redaction. An error on a later page is raised from the read that needed it, after the items of the earlier pages were delivered, and ends the iteration; the SDK never skips a page. A list ends when the next cursor is absent, `null` or empty, and an empty page with a next cursor continues. A page that returns the cursor that was just sent raises `PaginationException`, a direct child of `OpenAPIException`, after its items were delivered, instead of looping. There is no total limit and no collect-all: use `Flow.take`.

How each style ends and resumes: an id list passes the `last_id` or `next_cursor` of each page as the starting cursor of the next request and ends when a declared `has_more` is false. An offset list starts at the offset you pass, sends the offset past the items it received on each next request, and ends on an empty page or when a declared `has_more` is false. A page-number list sends the page you pass, or none, and then asks for the page after each one, and ends on an empty page or when a declared `has_more` is false. A next URL list takes the URL in the body of each page, follows it only within the origin of the client, and ends when the property is absent, `null` or empty. A cursor, offset or page that does not advance raises `PaginationException` as a token cursor does.

A list that is followed by a `Link` header (`rel="next"`, RFC 8288) takes the next URL from the header of each response. A next URL that leaves the scheme, host or port of the client is refused with `PaginationException` and nothing, no credentials either, is sent to it; such a method has no starting cursor, so it cannot resume.

A list whose page body carries the next URL in a property (a next URL list) is followed in the same way as a `Link` list: the URL is taken from the body of each response, a next URL that leaves the scheme, host or port of the client is refused with `PaginationException`, nothing is sent to it, and such a method cannot resume from a saved position.

The generator finds a paged operation by its names and shape. The operation must be a GET with one JSON 2xx response, and it must match exactly one of these styles. A token cursor is one query parameter among `cursor`, `after`, `page_token`, `next_token`, `continuation_token` and `marker`, paired with a next-cursor property among `next_cursor`, `next_page_token`, `next_token`, `next_marker`, `next_continuation_token`, `continuation_token` and `next` of the same type. An id cursor is one query parameter among `starting_after`, `after_id` and `after`, paired with a boolean `has_more` and a string `last_id` or `next_cursor` property. A `Link` list has a `Link` header declared on the response. An offset list has an `offset` query parameter with a `limit`, and a page-number list has a `page` query parameter with one of `per_page`, `page_size`, `size` or `limit`. A next URL list has no cursor parameter and a string property with `format: uri` or `uri-reference`, or one named `next_url`, `next_uri`, `nextlink` or `next_link`, that is optional or nullable. An operation that matches more than one style is ambiguous, and one that is streamed is never paged; either keeps only its plain method, and the generation log names it and says why. The `x-fern-pagination` and `x-speakeasy-pagination` (cursor type) extensions are read as hints. The generator option `paginationOverrides` (a JSON object that maps an operation id to `none` or to `{style, requestParam, responseProperty, itemsProperty, hasMoreProperty}`, where the style is `token`, `link`, `id`, `offset`, `page` or `body`) wins over a hint and over inference, and `pagination=off` switches the feature off.

### Custom HTTP client

`TransportOptions.builder().httpClient(myKtorClient)` sends every request through your own Ktor `HttpClient`, which must be built with `followRedirects = false` (`build()` refuses one that follows redirects). The SDK never closes a client you supply. It cannot be combined with `proxy`, `caCertPath` or `verifySsl(false)`.

### Cancellation

Operations are `suspend` functions: cancel the calling coroutine or wrap the call in `withTimeout`, and the call raises `kotlinx.coroutines.CancellationException`. `NetworkTimeoutException` is only for the SDK's own `TransportOptions` timeout. A `Job` set with `TransportOptions.builder().cancellationToken(job)` cancels every call of the client: `job.cancel()` aborts the calls in flight and refuses the later ones with a `CancellationException` ("The call was cancelled"). It covers a streamed body for its whole life: cancelling it while the body is open aborts the connection, and the next read raises the same error.

### Per-call options

`Client(host, defaultQueryParams = map)` sets query parameters for every request; one the call sends itself wins.

Every operation takes an options object, also one with no parameters and no security. It takes `timeout` (milliseconds, one end-to-end budget), `headers` (replace a header of the same name), `maxRetries` (`0` disables), `rawQuery`, `rawBody`, `omitHeaders` and `requestUrl` (see Request controls) for that call only, in place of the client-wide setting. `rawQuery` appends query text after the encoded query parameters exactly as written, for a parameter the specification does not declare; it may hold only URL query characters and complete percent-encodings, and anything else is refused before the request is sent. For example:

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.api.options.GetLiveOptions

suspend fun getLiveWithOptions(client: Client) {
    client.system.getLive(options = GetLiveOptions(timeout = 2_000, maxRetries = 0))
}
```

### Undocumented fields and endpoints

Send a field the document does not declare with `rawBody` in the per-call options: it is merged into the top level of a JSON object body after the documented properties, and a key with the name of a documented property replaces its value. Send a request to an endpoint the document does not describe with `request` on the client: it goes through the same authentication, retries, hooks, timeout and errors as a documented call and returns the status, headers, raw body and decoded JSON of the response. An absolute URL gets the credential of the client only when its scheme, host and port are those of the base URL; `credentialOrigins` allows other origins for one call.

```kotlin file
import com.zitadel.client.Client
import com.zitadel.client.api.options.GetLiveOptions

suspend fun getLiveWithRawBody(client: Client) {
    client.system.getLive(options = GetLiveOptions(rawBody = mapOf("extraField" to "value")))
}
```

```kotlin statements
import com.zitadel.client.Client
import kotlinx.coroutines.runBlocking

val client = Client.withToken("https://api.example.com", "token")
val result = runBlocking { client.request("GET", "/v1/ping", query = mapOf("verbose" to true)) }
println("${result.statusCode} ${result.data}")
```

### Request controls

- **Leave out a default header.** `omitHeaders = listOf("X-Team")` in the options sends one call as if neither the configuration nor the transport options held a default header of that name, in any case. A header you set on the call itself, and the credential, are still sent.
- **Call a URL the server returned.** `requestUrl = url` in the options runs an operation against an absolute `http` or `https` URL, such as a saved link or a delta link, and still returns its typed result. The URL takes the place of the base URL, the path and the documented query, so the path and query arguments of that call are not sent. The credential is sent only to the origin (scheme, host and port) of the base URL; your default headers are sent wherever the call goes. On a `...Pages` method the URL is the first page.
- **Build a request without sending it.** Every operation has an `...AsRequest` variant that returns a `BuiltRequest` with `method`, `url`, `headers` and `body`, for a batch or a sender of your own. It holds the credential, so do not log its headers. Nothing is sent, and the call hook is not called.
- **Read any response as a stream.** Every operation that returns a decoded body has a `...WithStreamingResponse` variant that returns a `ByteStream` as soon as the headers arrive, with the body unread and undecoded. Close it when you are done.
- **Name an uploaded file.** `BodySource.ofFile(Path.of("scan.pdf")).withFilename("invoice.pdf").withContentType("application/pdf")` sets the filename and the media type of a multipart file part. Without them the part is sent under the name of its field.
- **Number the attempts.** `TransportOptions.builder().attemptHeader("X-Attempt-Number")` sends the number of the attempt on every send, `1` for the first, so a server can tell a retry from a first attempt. It is off by default.
- **Compress request bodies.** `TransportOptions.builder().compressRequests(true)` sends JSON, form and text bodies gzipped. Streamed and multipart bodies are sent as they are, and a body that a server refuses with 415 is sent once more uncompressed. It is off by default.

### Raw responses, timeouts and the request id

Every operation has a `...WithHttpInfo` variant that returns an `ApiResult` with the status code, the headers, the raw body and the decoded data; it is the way to read a response header. `timeout` on the transport options is one end-to-end budget in milliseconds for the whole call (default 60000), and a call that exceeds it fails with `NetworkTimeoutException`. `TransportOptions.builder().injectRequestId(true)` adds a unique `X-Request-ID` header to every request unless you set your own.

### Cookie parameters

A cookie parameter is sent exactly as you give it when every character is a legal RFC 6265 cookie-octet: printable ASCII except space, double quote, comma, semicolon and backslash. A value with any other character fails with `IllegalArgumentException` before any request is sent, so percent-encode such a value first. The SDK never encodes a cookie value for you.

### Closing the client

`client.close()` closes the client, and closing it twice does nothing more. The client is marked closed at once, so a call that starts afterwards fails with `IllegalStateException`. A call already in flight finishes, retries included, and the connections the SDK created are released when the last one ends. Streams that are still open are cancelled. The SDK never closes a Ktor `HttpClient` you supplied.

### Response compression, logging and versioning

A compressed response is decoded for you, and [README.md](README.md) lists the encodings. The SDK logs nothing unless you add the logging hook; the README shows how, and lists the fields it writes. The package follows semantic versioning.

### Hooks and telemetry

Every operation calls one small, optional hook around the call. The hook can edit the request headers before the send and observe the status or the error afterwards. With no hook set nothing changes, and the hook is the only seam for tracing.

`start` runs once per operation call, however many sends happen inside it (retries, the one replay after a `401`), after the request headers are final and before the body is encoded. It receives the call (`operationId` as written in the spec, `method`, `urlTemplate`, the `url` without its query string and `serverAddress`) and the headers, which it may read and replace; what it sets is on every send of the call. It returns an observer, or nothing. The observer's `finish` runs exactly once, whatever way the call ends, with the `statusCode` (0 when no response arrived), the lower-cased response `headers` (nothing when no response arrived) and the very error the caller receives. An error thrown by `start` reaches the caller unchanged, nothing is sent and `finish` is not called; an error thrown by `finish` is swallowed. A hook never changes the result or the error of a call, and it also runs when you supply your own transport. Several hooks are combined with `chain`, which starts them in the order given and finishes them in the reverse order.

```kotlin statements
import com.zitadel.client.CallHook
import com.zitadel.client.CallObserver
import com.zitadel.client.Client

val hook = CallHook { info, headers ->
    headers["X-Request-Source"] = "reports"
    CallObserver { outcome -> println("${info.operationId} ended with ${outcome.statusCode}") }
}
val client = Client.withToken("https://api.example.com", "token", callHook = hook)
```

The hook runs inline on the calling coroutine, so it must not block.

The optional `OpenTelemetryCallHook` records one span, one request count and one duration value per call. It is built on the OpenTelemetry API package only; add `io.opentelemetry:opentelemetry-api` to your project to use it. The span is named with the operation id, has kind client and is a child of the active span; the hook injects `traceparent` itself. Attributes are `http.request.method`, `url.template`, `server.address`, `http.response.status_code` (only when a response arrived) and `error.type` (only on failure); the instruments are the counter `http.client.request.count` (unit `{request}`) and the histogram `http.client.request.duration` (unit `s`), whose own count equals the counter; the duration value is `CallOutcome.duration`, the time from the start of the call to its end, on the client's clock. The instrumentation scope is `zitadel-client` with the SDK version. Without a configured provider the hook does nothing.

```kotlin statements
import com.zitadel.client.Client
import com.zitadel.client.OpenTelemetryCallHook

val client = Client.withToken("https://api.example.com", "token", callHook = OpenTelemetryCallHook.create())
```

`OpenTelemetryCallHook.create(openTelemetry)` uses the instance you give it instead of the global one.

## API Methods

Each API group is exposed as a typed property on the client (e.g., `client.applications`). API classes have methods that correspond to OpenAPI operations, accepting typed request parameters and returning typed response models.

All API methods are asynchronous; call them from a coroutine.

## Models

A model constructor accepts any value and never raises: an out-of-range number, a string outside its pattern and an empty collection are all kept. A payload is checked only when it is decoded, where a required property that arrives as `null` or is missing and an enum string outside the declared set fail with `SerializationException`.

Models are generated as Kotlin data classes in the `com.zitadel.client.model` package; a model is copied with a changed property through `copy`.

```kotlin file
import com.zitadel.client.model.AddOriginResponse

fun withSamePattern(model: AddOriginResponse, other: AddOriginResponse): AddOriginResponse = model.copy(pattern = other.pattern)
```

## Binary / File Uploads

A raw binary request body is a `BodySource` (see Streaming). Multipart file parameters are typed as `BodySource` (`List<BodySource>` for a multi-file field), the same type as a raw binary body, and are streamed (see Streaming). A binary response body is returned as a `ByteStream` (see Streaming).

## Comment Style

Never place a comment on the same line as code. Use block comments (`/* ... */`); KDoc (`/** ... */`) is fine.

```good
/* This explains the logic */
val x = 1
```

```bad
// This explains the logic
val x = 1
```
