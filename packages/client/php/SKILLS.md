# Zitadel NextGen SDK - AI Agent Reference

## Installation

Add the SDK to your project via Composer:

```bash
composer require openapi/zitadel\client
```

## Quick Start

```php statements
use Zitadel\Client\Client;

$host = getenv('ZITADEL_NEXT_GEN_BASE_URL') ?: throw new \RuntimeException('ZITADEL_NEXT_GEN_BASE_URL is not set');
$token = getenv('ZITADEL_NEXT_GEN_TOKEN') ?: throw new \RuntimeException('ZITADEL_NEXT_GEN_TOKEN is not set');
$client = Client::withToken($host, $token);
try {
    $client->system->getLive();
} finally {
    $client->close();
}
```

## Authentication

Configure one optional credential per security scheme on the client, by name: `oauth2`, `sessionCookie` (`new Client(oauth2: $credential)`). Each operation uses the scheme its security requirement names; there is no per-call authenticator.

All authentication is handled via `Authenticator` implementations passed to the client constructor.

### Security schemes

- `sessionCookie`: The session cookie issued at session creation or superseding handoff exchange. A browser holds it as `__Host-zitadel_session`, with `Secure`. Over plain http to a loopback host (`localhost`, `127.0.0.1`, `::1`) the server sets it as `zitadel_session` instead, without `Secure` or the prefix, so that Safari keeps it, and accepts that name there too; `__Host-zitadel_session` takes precedence. A program sends `__Host-zitadel_session` over any transport. A missing or invalid cookie yields `401` with code `auth.unauthorized` and the message `Missing or invalid session token.` Cross-site request forgery (CSRF) protection: a state-changing request that this cookie authenticates must come from the same origin. A cross-site browser request is refused with `403` and code `auth.csrf_invalid`. Every such request must also send the session's token from `GET /sessions/me/csrf` in the `X-Zitadel-CSRF` header, or it answers the same `403`. The only exceptions are the `POST …/query` reads and `POST /invitations/lookup`, which need no token. Safe methods (`GET`) are not checked. A request a project secret authenticates is not affected.

### Bearer Token

```php statements
use Zitadel\Client\Client;
use Zitadel\Client\Auth\BearerAuthenticator;

$authenticator = new BearerAuthenticator('https://api.example.com', 'your-token');
$client = new Client($authenticator);
```

A generated authenticator of a basic, bearer, API key, OAuth 2 or OpenID Connect scheme reads each credential from an environment variable when you pass `null` (read once when the authenticator is built, an empty value counts as unset, a missing credential throws `InvalidArgumentException`; an argument always wins):

- `Oauth2SchemeClientCredentialsAuthenticator` reads `ZITADEL_NEXT_GEN_CLIENT_ID` for `clientId`.
- `Oauth2SchemeClientCredentialsAuthenticator` reads `ZITADEL_NEXT_GEN_CLIENT_SECRET` for `clientSecret`.
- `SessionCookieAuthenticator` reads `ZITADEL_NEXT_GEN_API_KEY` for `apiKey`.

The prefix `ZITADEL_NEXT_GEN` comes from the `envVarPrefix` generator option. Pass a `\Closure` as the third argument of `BearerAuthenticator` to supply a rotating token on every request. The base classes read no variable; the OAuth 2 and OpenID Connect authenticators take their credentials as arguments.

### API Key

```php statements
use Zitadel\Client\Client;
use Zitadel\Client\Auth\ApiKeyAuthenticator;
use Zitadel\Client\Auth\ApiKeyLocation;

$authenticator = new ApiKeyAuthenticator('https://api.example.com', 'key-name', 'key-value', ApiKeyLocation::HEADER);
$client = new Client($authenticator);
```

### OAuth2 Client Credentials

```php statements
use Zitadel\Client\Client;
use Zitadel\Client\Auth\OAuth\OAuth2ClientCredentialsAuthenticator;

$authenticator = new OAuth2ClientCredentialsAuthenticator(
    'https://api.example.com', 'client-id', 'client-secret', 'https://auth.example.com/token', []);
$client = new Client($authenticator);
```

### OAuth2 Authorization Code

```php statements
use Zitadel\Client\Client;
use Zitadel\Client\Auth\OAuth\OAuth2AuthorizationCodeAuthenticator;

$authenticator = new OAuth2AuthorizationCodeAuthenticator(
    'https://api.example.com', 'client-id', 'client-secret',
    'https://auth.example.com/authorize', 'https://auth.example.com/token',
    'https://app.example.com/callback', []);
$client = new Client($authenticator);
$authenticator->exchangeCode('authorization-code');
```

### Credentials per security scheme

The client takes one optional credential per security scheme, named after the scheme (`new Client(oauth2: $credential)`): `oauth2`, `sessionCookie`. Each operation uses the scheme its security requirement names (the first alternative whose schemes are all configured; the schemes of one alternative are sent together) and sends no credential of another scheme. An operation has no per-call authenticator. The authenticator given first (`Client::withToken()`) is used for a secured operation only when no scheme credential is configured.

### Credentials from the environment

The authenticator of a basic, bearer, API key, OAuth 2 or OpenID Connect security scheme takes its credentials as arguments, or reads each one from an environment variable when you pass `null`. Every variable is named `ZITADEL_NEXT_GEN_` followed by the field (`TOKEN`, `USERNAME`, `PASSWORD`, `API_KEY`, `CLIENT_ID`, `CLIENT_SECRET`, `REDIRECT_URI`); when two schemes have a field of the same name, the scheme id sits between the two so that no scheme reads another's secret. Set the prefix with the `envVarPrefix` generator option.

- `Oauth2SchemeClientCredentialsAuthenticator` reads `ZITADEL_NEXT_GEN_CLIENT_ID` for `clientId`.
- `Oauth2SchemeClientCredentialsAuthenticator` reads `ZITADEL_NEXT_GEN_CLIENT_SECRET` for `clientSecret`.
- `SessionCookieAuthenticator` reads `ZITADEL_NEXT_GEN_API_KEY` for `apiKey`.

An argument always wins over the environment, an empty variable counts as unset, and the variable is read once, when the authenticator is built. A credential that is neither passed nor in the environment throws `InvalidArgumentException` at that point, so a missing credential never waits for the first request. Pass a `\Closure` token provider (`new BearerAuthenticator($host, null, fn (): string => $vault->token())`) to supply a rotating credential; it is called for every request. The base classes `BearerAuthenticator`, `BasicAuthenticator`, `ApiKeyAuthenticator`, the OAuth 2 authenticators and `OpenIdConnectAuthenticator` read no variable: only the generated authenticator of a scheme knows its name.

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

- `ClientAuthMethod::Body` (default) sends them as `application/x-www-form-urlencoded` parameters in the request body.
- `ClientAuthMethod::Basic` sends them as an HTTP Basic `Authorization` header.

Override the default if your authorization server only accepts one form:

```php statements
use Zitadel\Client\Auth\OAuth\ClientAuthMethod;
use Zitadel\Client\Auth\OAuth\OAuth2ClientCredentialsAuthenticator;

$authenticator = new OAuth2ClientCredentialsAuthenticator(
    'https://api.example.com', 'client-id', 'client-secret', 'https://auth.example.com/token', [],
    clientAuthMethod: ClientAuthMethod::Basic);
```

## Servers

If the OpenAPI spec defines multiple servers, the generated `Zitadel\Client\Servers` class exposes each as a `ServerConfiguration` static method (e.g., `Servers::server0()`, `Servers::server1()`, ...) plus a `Servers::all()` array. A server the spec gives a name is also found by that name with `Servers::byName('name')`, which fails with `\InvalidArgumentException` when no server has the name. Pass the desired server's URL to the client:

```php statements
use Zitadel\Client\Client;
use Zitadel\Client\Servers;

$client = Client::withToken(Servers::server0()->getUrl(), 'your-token');
```

## Testing

The `Authenticator` interface is the seam for tests: substitute a fake authenticator that returns a known header map, and assert your code calls the API the way you expect.

```php statements
use Zitadel\Client\Client;
use Zitadel\Client\Auth\Authenticator;
use Zitadel\Client\CancellationToken;

$fake = new class implements Authenticator {
    public function getHost(): string { return 'https://api.example.com'; }
    public function getAuthHeaders(?CancellationToken $cancellationToken = null): array {
        return ['Authorization' => 'Bearer test-token'];
    }
    public function getQueryParams(): array { return []; }
    public function getCookieParams(): array { return []; }
};

$client = new Client($fake);
```

## Error Handling

An `ApiException` carries `getRequestMethod()` and `getRequestPath()` (no query string) next to `getStatusCode()`.

Every failure the SDK raises derives from `OpenAPIException`; catching it handles them all. It has four direct subtypes: `ApiException` (an HTTP response or transport failure), `SerializationException` (a request or response body that cannot be encoded or decoded), `OAuth2ServerException` (the token endpoint answered with an error) and `OAuth2TokenException` (the token response was unusable). The last two are raised from the first authenticated call, so they are siblings of `ApiException`, not subclasses. The error hierarchy is:

- `OpenAPIException` (root)
  - `SerializationException`
  - `OAuth2ServerException`
  - `OAuth2TokenException`
  - `ApiException`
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

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Api\Options\GetApplicationOptions;
use Zitadel\Client\Errors\ApiException;
use Zitadel\Client\Errors\NotFoundException;
use Zitadel\Client\Errors\ClientException;
use Zitadel\Client\Errors\ServerException;
use Zitadel\Client\Errors\OpenAPIException;

function getApplicationOrReport(Client $client, string $projectId, string $applicationId, ?GetApplicationOptions $options): void
{
    try {
        $client->applications->getApplication($projectId, $applicationId, $options);
    } catch (NotFoundException $e) {
        echo "Not found: " . $e->getMessage();
    } catch (ClientException $e) {
        echo "Client error " . $e->getStatusCode() . ": " . $e->getMessage();
    } catch (ServerException $e) {
        echo "Server error: " . $e->getMessage();
    } catch (ApiException $e) {
        echo "API error: " . $e->getMessage();
    } catch (OpenAPIException $e) {
        echo "SDK error: " . $e->getMessage();
    }
}
```

## Configuration

### Custom Transport Options

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Auth\Authenticator;
use Zitadel\Client\TransportOptions;

function clientWithTransport(Authenticator $authenticator): Client
{
    $transport = TransportOptions::builder()
        ->proxy('http://proxy:3128')
        ->timeout(5000)
        ->build();

    return new Client($authenticator, $transport);
}
```

`TransportOptions::builder()->contentDecoder(name, decoder)` registers a response decoder for a `Content-Encoding` the SDK has no codec for: on a buffered call the name is advertised in `Accept-Encoding` after the built-in codecs and a body sent with it is decoded through the decoder, a function from the encoded body bytes to the decoded bytes.

`TransportOptions::builder()->maxResponseBytes(n)` bounds a buffered response body to `n` bytes (off by default): a body that passes it, on the wire or once decompressed, fails with `ResponseTooLargeException` and is never retried. A streamed response is not bounded by it.

### Retries

`TransportOptions::builder()->maxRetries(int)` sets the retries after a transient failure (default 2; 0 disables). Network errors before a response and 408, 409, 429 and 5xx (not 501) are retried with a 0.5 s to 8 s backoff and `Retry-After` honoured (at most 60 s). The retries stay inside the request timeout, a single-use `BodySource`, or a multipart body with a single-use file part, is never retried, and each retry rebuilds the headers, authentication included. `shouldRetry` in the per-call options is given each failed attempt and the decision of the SDK, and its answer decides for that call. An operation whose document sets `x-fern-retries` with `disabled: true` is sent once.

```php statements
use Zitadel\Client\TransportOptions;

$transport = TransportOptions::builder()->maxRetries(0)->build();
```

`TransportOptions::builder()->clock($clock)` injects the clock the SDK reads time from: a PSR-20 `ClockInterface` (by default `null`, which uses `SystemClock`) that supplies the time for token expiry, `Retry-After` dates and call deadlines. A test passes a clock whose time it controls. `TransportOptions::builder()->jitter(false)` turns off the random jitter on retry waits, which is on by default, so each wait is exactly the computed delay.

### Streaming

An operation whose success response is binary (an octet stream, an image, `type: string, format: binary`) returns a `ByteStream` instead of the whole body in memory, so a large download never has to fit in memory. The call returns as soon as the response headers arrive, and the body is read as you consume it. A `ByteStream` has the status code, the lower-cased headers and an idempotent `close()` that aborts the connection instead of draining it, so close it when you stop early (try/finally). `readAll()` reads the rest into memory and leaves the stream closed.

The call `timeout` covers the wait for the response headers and stops there. `idleTimeout` (in `TransportOptions`, default 60 seconds, `0` or `null` disables it) bounds the gap between two reads of the body and raises `NetworkTimeoutException`. Retries, redirects, token refresh and the error contract apply up to the headers exactly as for a buffered call; a request is never retried after the first body byte, and a non-2xx status raises the usual typed error with its body read up to 64 KiB and never returns a stream. A connection reset, or a body that ends before its declared `Content-Length`, raises `StreamException`, a `NetworkException` with status 0. `client.close()` cancels the streams that are still open, and their next read raises the closed-client error. A custom transport that does not implement `sendStreaming` (the `StreamingApiClient` interface) fails a stream call with `BadMethodCallException` naming it, and its buffered calls keep working.

An operation whose request body is raw binary (`type: string, format: binary`) takes a `BodySource` instead of buffering the bytes, so a large upload never has to fit in memory. A `BodySource` is replayable, made with `BodySource::of($bytes)`, `BodySource::ofFile($path)` or `BodySource::fromFactory($factory)` (a factory that opens a fresh stream each time), or single use, made with `BodySource::once($stream)`. The body is sent as it is read: a known length (bytes, a file, or a length you pass) goes out as `Content-Length` and an unknown length is sent chunked. A replayable body is read again for a retry after a 5xx, a 429 or a network error and for a 307 or 308 redirect. A single-use body is never retried, so the original error is raised unchanged, and a 307 or 308 is refused with `Refusing to replay a streamed request body`; it is never buffered to make a replay possible. The SDK never closes a stream you pass to `BodySource::once` and closes the streams it opens itself from a file or a factory. A 401 that refreshes the token follows the same rule, and an event stream request with a single-use body is never reconnected. A multipart file part is a `BodySource` too, and it is streamed: the parts are sent in order and each file part is read from its source as the body is sent, never held whole in memory, with `Content-Length` when every part's length is known and chunked otherwise. A multipart body is sent again for a retry, a redirect or a token refresh only when every file part is replayable.

An operation whose success response is JSON Lines (`application/x-ndjson`, `application/jsonl`, `application/jsonlines`), a JSON text sequence (`application/json-seq`, or a `+json-seq` type such as `application/geo+json-seq`) or server-sent events (`text/event-stream`) has no buffered method. It has a `<operation>Stream` method that takes the operation's parameters, its options object and a trailing `StreamOptions`, and returns a `\Generator` of the schema type or an `SseStream<T>` of `ServerSentEvent<T>` (`id`, `event`, `data`, `retry` and the raw `data` text; `T` is the schema of the `data`, or a string). Iterate it, and close it when you stop early (leave the `foreach`; an `SseStream` also has `close()`, and a stream that is dropped releases its connection). A JSON Lines line or JSON sequence record that does not decode or is `null`, and a line or event longer than `maxEventBytes` (1 MiB), raise `SerializationException` and end the stream. A JSON sequence record starts with the RS byte (0x1E) and may span lines; a body with no RS byte is an error naming record 1.

An event stream reconnects when the connection ends, fails or stays silent for the idle timeout: it asks again with fresh headers and `Last-Event-ID`, waits the server's `retry` value or `reconnectDelay` (1 second, doubling to 30 seconds with jitter), and raises the last failure after `maxReconnects` failures in a row without an event (5; 0 for a request with a body; `-1` is unlimited). It never reconnects after a 204, a status other than 408, 429 and 5xx, a response that is not `text/event-stream`, a cancellation or `client.close()`. An event named `error` raises `ApiException` with the response status and the data as its body, and a comment line such as a heartbeat counts as activity for the idle timeout. The generator option `sseTerminator` names a data value (such as `[DONE]`) that ends the stream and is not delivered. `StreamOptions` also takes `idleTimeout` and `lastEventId`.

### Pagination

An operation that returns a list one page at a time has a `<operation>Pages` method next to its plain method. It takes the same parameters in the same order and returns a `Paginator<T, C>`, where `T` is the item type and `C` is the type of the cursor parameter. The method sends no request: the first request goes out when you first read an item or a page, and each next request goes out only when you ask for more, so stopping early sends nothing further and leaves nothing to close. Iterate the paginator for the items, call `items()` for the same items as a generator, or call `pages()` for `Page<T, C>` values with `items`, `nextCursor` and `result`, the same `ApiResult` that the `WithHttpInfo` variant returns, so the status and headers stay reachable. Iterating again starts again from the starting position.

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Api\Options\ListBrandingOptions;

function listEverything(Client $client, string $projectId, ?ListBrandingOptions $options): void
{
    $list = $client->branding->listBrandingPages($projectId, $options);
    foreach ($list as $item) {
        print_r($item);
    }
    foreach ($list->pages() as $page) {
        echo count($page->items) . ' items, status ' . $page->result->statusCode . "\n";
    }
}
```

Pagination covers the token cursor, id cursor, offset, page number, `Link` header and next URL in the body styles. The override option and the vendor hints are as described in the readme.

The cursor you pass to the method is the starting position, and the next cursor of a page resumes the list: pass it as the starting cursor of a new call. The page size and every other parameter, option and header are repeated unchanged on each page request, and each page is an ordinary call with its own retries, timeout, redirects, authentication and redaction. An error on a later page is raised from the read that needed it, after the items of the earlier pages were delivered, and ends the iteration; the SDK never skips a page. A list ends when the next cursor is absent, `null` or empty, and an empty page with a next cursor continues. A page that returns the cursor that was just sent raises `PaginationException`, a direct child of `OpenAPIException`, after its items were delivered, instead of looping. There is no total limit and no collect-all: stop the loop when you have enough.

How each style ends and resumes: an id list passes the `last_id` or `next_cursor` of each page as the starting cursor of the next request and ends when a declared `has_more` is false. An offset list starts at the offset you pass, sends the offset past the items it received on each next request, and ends on an empty page or when a declared `has_more` is false. A page-number list sends the page you pass, or none, and then asks for the page after each one, and ends on an empty page or when a declared `has_more` is false. A next URL list takes the URL in the body of each page, follows it only within the origin of the client, and ends when the property is absent, `null` or empty. A cursor, offset or page that does not advance raises `PaginationException` as a token cursor does.

A list that is followed by a `Link` header (`rel="next"`, RFC 8288) takes the next URL from the header of each response. A next URL that leaves the scheme, host or port of the client is refused with `PaginationException` and nothing, no credentials either, is sent to it; such a method has no starting cursor, so it cannot resume.

A list whose page body carries the next URL in a property (a next URL list) is followed in the same way as a `Link` list: the URL is taken from the body of each response, a next URL that leaves the scheme, host or port of the client is refused with `PaginationException`, nothing is sent to it, and such a method cannot resume from a saved position.

The generator finds a paged operation by its names and shape. The operation must be a GET with one JSON 2xx response, and it must match exactly one of these styles. A token cursor is one query parameter among `cursor`, `after`, `page_token`, `next_token`, `continuation_token` and `marker`, paired with a next-cursor property among `next_cursor`, `next_page_token`, `next_token`, `next_marker`, `next_continuation_token`, `continuation_token` and `next` of the same type. An id cursor is one query parameter among `starting_after`, `after_id` and `after`, paired with a boolean `has_more` and a string `last_id` or `next_cursor` property. A `Link` list has a `Link` header declared on the response. An offset list has an `offset` query parameter with a `limit`, and a page-number list has a `page` query parameter with one of `per_page`, `page_size`, `size` or `limit`. A next URL list has no cursor parameter and a string property with `format: uri` or `uri-reference`, or one named `next_url`, `next_uri`, `nextlink` or `next_link`, that is optional or nullable. An operation that matches more than one style is ambiguous, and one that is streamed is never paged; either keeps only its plain method, and the generation log names it and says why. The `x-fern-pagination` and `x-speakeasy-pagination` (cursor type) extensions are read as hints. The generator option `paginationOverrides` (a JSON object that maps an operation id to `none` or to `{style, requestParam, responseProperty, itemsProperty, hasMoreProperty}`, where the style is `token`, `link`, `id`, `offset`, `page` or `body`) wins over a hint and over inference, and `pagination=off` switches the feature off.

### Custom HTTP client

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Psr18ApiClient;
use Psr\Http\Client\ClientInterface;
use Psr\Http\Message\RequestFactoryInterface;
use Psr\Http\Message\StreamFactoryInterface;

/* $httpClient is any PSR-18 client with redirects disabled; $psr17 is any PSR-17 factory. */
function clientWithHttpClient(
    ClientInterface $httpClient,
    RequestFactoryInterface&StreamFactoryInterface $psr17,
    string $token
): Client {
    $apiClient = new Psr18ApiClient($httpClient, $psr17, $psr17);

    return Client::withToken('https://api.example.com', $token, null, $apiClient);
}
```

The SDK sends every request through your client and never closes it. Combining a supplied client with `proxy`, `caCertPath` or `verifySsl(false)` throws `InvalidArgumentException`.

### Cancellation

Pass a `CancellationToken` in the options of a call (`cancellationToken:`) or to the transport (`TransportOptions::builder()->cancellationToken($token)`); the two are linked and either one cancels the call. `cancel()` makes the call raise `CancelledException`, never `NetworkTimeoutException` and never an `OpenAPIException`; `isCancelled()` reads the state. An already cancelled token refuses the call before any request, a token request included. The bundled Symfony transport aborts a request in flight, a stream at its next read for as long as its body is open, or a paged iteration; a PSR-18 client is checked before each request only, and a custom `ApiClient` when the call starts. An authenticator receives the token of the call it authenticates as the argument of `getAuthHeaders()`.

### Per-call options

`new Client(..., defaultQueryParams: $map)` sets query parameters for every request; one the call sends itself wins.

Every operation takes an options object as its last argument, including one with no parameters and no security scheme, and it carries `timeout` (ms), `headers`, `maxRetries`, `rawQuery`, `rawBody`, `omitHeaders`, `requestUrl` (see Request controls) and `shouldRetry` for that call only, replacing the transport settings. `rawQuery` appends query text after the encoded query parameters exactly as written, for a parameter the specification does not declare; it may hold only URL query characters and complete percent-encodings, and anything else is refused before the request is sent.

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Errors\CancelledException;
use Zitadel\Client\Api\Options\GetLiveOptions;

function getLiveWithinTwoSeconds(Client $client): void
{
    $client->system->getLive(new GetLiveOptions(timeout: 2000, headers: ['X-Tenant' => 'acme'], maxRetries: 0));
}
```

### Undocumented fields and endpoints

Send a field the document does not declare with `rawBody` in the per-call options: it is merged into the top level of a JSON object body after the documented properties, and a key with the name of a documented property replaces its value. Send a request to an endpoint the document does not describe with `request` on the client: it goes through the same authentication, retries, hooks, timeout and errors as a documented call and returns the status, headers, raw body and decoded JSON of the response. An absolute URL gets the credential of the client only when its scheme, host and port are those of the base URL; `credentialOrigins` allows other origins for one call.

```php file
use Zitadel\Client\Client;
use Zitadel\Client\Api\Options\GetLiveOptions;

function getLiveWithAnExtraField(Client $client): void
{
    $client->system->getLive(new GetLiveOptions(rawBody: ['experimental' => true]));
}
```

```php file
use Zitadel\Client\Client;
use Zitadel\Client\RequestOptions;

function sendUndocumentedRequest(Client $client): mixed
{
    $result = $client->request('POST', '/preview/items', ['dryRun' => true], null, ['name' => 'sample'], new RequestOptions(timeout: 2000));

    return $result->data;
}
```

### Request controls

- **Leave out a default header.** `omitHeaders: ['X-Team']` in the per-call options sends one call as if neither the configuration nor the transport options held a default header of that name, in any case. A header you set on the call itself, and the credential, are still sent.
- **Call a URL the server returned.** `requestUrl: $url` in the per-call options runs an operation against an absolute `http` or `https` URL, such as a saved link or a delta link, and still returns its typed result. The URL takes the place of the base URL, the path and the documented query, so the path and query arguments of that call are not sent. The credential is sent only to the origin (scheme, host and port) of the base URL; your default headers are sent wherever the call goes. On a `...Pages` method the URL is the first page.
- **Build a request without sending it.** Every operation has an `...AsRequest` variant that returns a `BuiltRequest` with `method`, `url`, `headers` and `body`, for a batch or a sender of your own. It holds the credential, so do not log its headers. Nothing is sent, and the call hook is not called.
- **Read any response as a stream.** Every operation that returns a decoded body has a `...WithStreamingResponse` variant that returns a `ByteStream` as soon as the headers arrive, with the body unread and undecoded. Close it when you are done.
- **Name an uploaded file.** `BodySource::ofFile('scan.pdf')->withFilename('invoice.pdf')->withContentType('application/pdf')` sets the filename and the media type of a multipart file part. Without them the part is sent under the name of its field.
- **Number the attempts.** `TransportOptions::builder()->attemptHeader('X-Attempt-Number')` sends the number of the attempt on every send, `1` for the first, so a server can tell a retry from a first attempt. It is off by default.
- **Compress request bodies.** `TransportOptions::builder()->compressRequests(true)` sends JSON, form and text bodies gzipped. Streamed and multipart bodies are sent as they are, and a body that a server refuses with 415 is sent once more uncompressed. It is off by default.

### Raw responses, timeouts and the request id

Every operation has a `...WithHttpInfo` variant that returns an `ApiResult` with the status code, the headers, the raw body and the decoded data; it is the way to read a response header. `timeout` on the transport options is one end-to-end budget in milliseconds for the whole call (default 60000), and a call that exceeds it fails with `NetworkTimeoutException`. `TransportOptions::builder()->injectRequestId(true)` adds a unique `X-Request-ID` header to every request unless you set your own.

### Cookie parameters

A cookie parameter is sent exactly as you give it when every character is a legal RFC 6265 cookie-octet: printable ASCII except space, double quote, comma, semicolon and backslash. A value with any other character fails with `\InvalidArgumentException` before any request is sent, so percent-encode such a value first. The SDK never encodes a cookie value for you.

### Closing the client

`$client->close()` closes the client, and closing it twice does nothing more. The client is marked closed at once, so a call that starts afterwards fails with `\LogicException`. A call already in flight finishes, retries included, and the connections the SDK created are released when the last one ends. Streams that are still open are cancelled. The SDK never closes a PSR-18 client you supplied.

### Response compression, logging and versioning

A compressed response is decoded for you, and [README.md](README.md) lists the encodings. The SDK logs nothing unless you add the logging hook; the README shows how, and lists the fields it writes. The package follows semantic versioning.

### Hooks and telemetry

One optional hook runs around every call: `Client::withToken($host, $token, callHook: $hook)` (or `Configuration::builder()->callHook($hook)`). `CallHook::start($info, $headers)` runs once per call after the headers are final and may edit them; it returns a `CallObserver` (or `null`) whose `finish($outcome)` runs exactly once with the status (`0` when no response arrived), the lower-cased headers (`null` when none arrived), the error and the `duration` (the time from the start of the call to its end, on the client's clock). `CallInfo::$clock` is the clock the client was built with. An error from `start` reaches the caller; an error from `finish` is swallowed. `CallHookChain::chain($a, $b)` starts in order and finishes in reverse. `OpenTelemetryCallHook::create()` records one span, `http.client.request.count` and `http.client.request.duration` per call; it needs `open-telemetry/api` (`composer require open-telemetry/api`).

## API Methods

Each API group is exposed as a typed property on the client (e.g., `$client->applications`). API classes have methods that correspond to OpenAPI operations, accepting typed request parameters and returning typed response models.

## Models

Models are generated as PHP classes under the `Zitadel\Client\Models` namespace. They are immutable: properties are `readonly` and `withX()` returns a changed copy. A `oneOf` or `anyOf` wrapper has `fromX()`, `isX()` and `asX()` per variant, and an operation with several 2xx responses returns such a wrapper decoded by the status code that arrived.

```php file
use Zitadel\Client\Models\AddOriginResponse;

function withPatternFrom(AddOriginResponse $model, AddOriginResponse $other): AddOriginResponse
{
    return $model->withPattern($other->pattern);
}
```

## Binary / File Uploads

A raw binary request body is a `BodySource` (see Streaming). Multipart file parameters are typed as `BodySource` (`BodySource[]` for a multi-file field), the same type as a raw binary body, and are streamed (see Streaming). A binary response body is returned as a `ByteStream`, a PSR-7 `StreamInterface` (see Streaming).

## Comment Style

Never place a comment on the same line as code. Use block comments (`/* ... */`); PHPDoc (`/** ... */`) is fine.

```good
/* This explains the logic */
$x = 1;
```

```bad
// This explains the logic
$x = 1;
```
