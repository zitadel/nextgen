# Zitadel NextGen SDK - AI Agent Reference

## Installation

```bash
go get zitadelclient
```

## Quick Start

```go statements
import (
	"log"
	"os"

	"zitadelclient/pkg"
)

host := os.Getenv("ZITADEL_NEXT_GEN_BASE_URL")
if host == "" {
	log.Fatal("ZITADEL_NEXT_GEN_BASE_URL is not set")
}
token := os.Getenv("ZITADEL_NEXT_GEN_TOKEN")
if token == "" {
	log.Fatal("ZITADEL_NEXT_GEN_TOKEN is not set")
}
client, err := zitadelclient.NewClientWithToken(host, token, nil)
if err != nil {
	return err
}
defer func() { _ = client.Close() }()
```

## Authentication

All authentication is handled via `Authenticator` implementations passed to the client constructor.

### Security schemes

- `sessionCookie`: The session cookie issued at session creation or superseding handoff exchange. A browser holds it as `__Host-zitadel_session`, with `Secure`. Over plain http to a loopback host (`localhost`, `127.0.0.1`, `::1`) the server sets it as `zitadel_session` instead, without `Secure` or the prefix, so that Safari keeps it, and accepts that name there too; `__Host-zitadel_session` takes precedence. A program sends `__Host-zitadel_session` over any transport. A missing or invalid cookie yields `401` with code `auth.unauthorized` and the message `Missing or invalid session token.` Cross-site request forgery (CSRF) protection: a state-changing request that this cookie authenticates must come from the same origin. A cross-site browser request is refused with `403` and code `auth.csrf_invalid`. Every such request must also send the session's token from `GET /sessions/me/csrf` in the `X-Zitadel-CSRF` header, or it answers the same `403`. The only exceptions are the `POST …/query` reads and `POST /invitations/lookup`, which need no token. Safe methods (`GET`) are not checked. A request a project secret authenticates is not affected.

### Bearer Token

```go file
import (
	"zitadelclient/pkg"
	"zitadelclient/pkg/auth"
)

func newClient() (*zitadelclient.Client, error) {
	authenticator, err := auth.NewBearerAuthenticator("https://api.example.com", "your-token")
	if err != nil {
		return nil, err
	}
	return zitadelclient.NewClient(authenticator, nil), nil
}
```

### API Key

```go file
import (
	"zitadelclient/pkg"
	"zitadelclient/pkg/auth"
)

func newClient() (*zitadelclient.Client, error) {
	authenticator, err := auth.NewApiKeyAuthenticator("https://api.example.com", "key-name", "key-value", auth.ApiKeyLocationHeader)
	if err != nil {
		return nil, err
	}
	return zitadelclient.NewClient(authenticator, nil), nil
}
```

### OAuth2 Client Credentials

```go file
import (
	"zitadelclient/pkg"
	"zitadelclient/pkg/auth/oauth"
)

func newClient() *zitadelclient.Client {
	authenticator := oauth.NewOAuth2ClientCredentialsAuthenticator(
		"https://api.example.com", "client-id", "client-secret", "https://auth.example.com/token", nil)
	return zitadelclient.NewClient(authenticator, nil)
}
```

### OAuth2 Authorization Code

```go file
import (
	"zitadelclient/pkg"
	"zitadelclient/pkg/auth/oauth"
)

func newClient() *zitadelclient.Client {
	authenticator := oauth.NewOAuth2AuthorizationCodeAuthenticator(
		"https://api.example.com", "client-id", "client-secret",
		"https://auth.example.com/authorize", "https://auth.example.com/token",
		"https://app.example.com/callback", nil, "")
	return zitadelclient.NewClient(authenticator, nil)
}
```

### Credentials per security scheme

`NewClientWithCredentials(host, zitadelclient.Credentials{...}, transportOptions)` takes one optional `Authenticator` for each security scheme of the API, in a field named after the scheme. Each operation uses the credential of the first scheme in its own security requirement that you configured, and there is no per-call override. The single authenticator, when there is one, serves an operation none of your scheme credentials matches. An operation that declares no security never sends a credential.

### Credentials from the environment

`NewClientWithToken(host, accessToken, transportOptions)` resolves each credential once, when the client is built: the argument wins, then `ZITADEL_NEXT_GEN_BASE_URL` for the host and `ZITADEL_NEXT_GEN_TOKEN` for the token; an empty value counts as unset, and a credential that cannot be resolved returns `ErrMissingCredential`. `NewClientWithTokenProvider(host, provider, transportOptions)` takes a `func(ctx context.Context) (string, error)` that runs for every request.

`NewClientWithCredentials(host, zitadelclient.Credentials{...}, transportOptions)` takes one optional authenticator per security scheme, named after the scheme; each operation uses the credential of the scheme its spec requires and there is no per-call override. Each security scheme has its own authenticator constructor, which resolves a credential the same way: a value you pass wins, an empty string is read once from the scheme's variable (an empty variable counts as unset), and a credential found in neither place returns an error matching `auth.ErrMissingCredential` that names the variable. A Bearer scheme also has `New<Scheme>AuthenticatorWithProvider(host, provider)`, which reads no variable.

- `ZITADEL_NEXT_GEN_CLIENT_ID`: the `clientId` of the `oauth2` scheme
- `ZITADEL_NEXT_GEN_CLIENT_SECRET`: the `clientSecret` of the `oauth2` scheme
- `ZITADEL_NEXT_GEN_REDIRECT_URI`: the `redirectUri` of the `oauth2` scheme
- `ZITADEL_NEXT_GEN_API_KEY`: the `apiKey` of the `sessionCookie` scheme

### OAuth2 token lifecycle

#### Async authentication

OAuth2 authenticators resolve the access token by making an HTTP call to the token endpoint, which happens before the request carrying it is sent.

#### Refresh tokens

When an OAuth2 grant (Authorization Code, Password, or OpenID Connect) returns a `refresh_token` alongside the access token, the generated `OAuth2TokenManager` will automatically use `grant_type=refresh_token` to obtain a fresh access token when the cached one expires. If the refresh attempt fails (for example because the refresh token itself has been revoked or has expired), the token manager falls back to re-running the original grant. Client Credentials never receives a refresh token; that flow always re-runs the client-credentials grant.

#### Expired tokens

When an OAuth2 or OpenID Connect call is answered with 401, the cached access token is dropped (the refresh token is kept) and the request is sent once more with fresh headers. A second 401 is reported as `UnauthorizedException`. A single-use body, or a multipart body with a single-use file part, is not sent again. API key, basic and bearer authenticators never send a request again unless a challenge callback gives new credentials, and a call that carries its own `Authorization` header is never sent again. The README shows step-up authentication and CIBA with such a callback.

#### PKCE

The authorization code and OpenID Connect flows use PKCE with S256 (RFC 7636). `BuildAuthorizationURL` adds the `code_challenge` to the URL and keeps the matching verifier in the authenticator, and `ExchangeCode` sends it as `code_verifier`. Build the URL and exchange the code on the same authenticator.

#### Token caching

The token manager caches the access token in memory and refreshes it before its declared expiry, by one safety margin of `60` seconds or half of the token's lifetime, whichever is smaller. The margin avoids a race where a token returned by `/token` could be rejected by the API moments later because the clocks of the two services drift. A token valid for 60 seconds is therefore reused for 30 seconds. A token response without `expires_in` is cached until the API answers 401 or the token is invalidated.

#### Saving and revoking a token

An OAuth2 or OpenID Connect authenticator keeps its token in memory. To use it again in a later process, save the token that `SetTokenListener` hands you after every grant and refresh, and give it to `RestoreToken` before the first call. `SetTokenParams` adds parameters such as `audience` to every token request. `RevokeToken` ends the token at the revocation URL of the server (RFC 7009) and forgets it, for a sign-out. The URL is the argument of the call, or else the one set with `SetRevocationURL`, which starts as the `x-revocation-url` of the security scheme; with neither, the call fails and nothing is sent. A refused revocation keeps the token, so the call can be repeated.

#### Client authentication method

OAuth2 clients can transmit their `client_id` and `client_secret` to the token endpoint two ways (RFC 6749 §2.3.1):

- `ClientAuthMethodBody` (default) sends them as `application/x-www-form-urlencoded` parameters in the request body.
- `ClientAuthMethodBasic` sends them as an HTTP Basic `Authorization` header.

Override the default if your authorization server only accepts one form:

```go file
import (
	"zitadelclient/pkg"
	"zitadelclient/pkg/auth/oauth"
)

func newAuthenticator() zitadelclient.Authenticator {
	return oauth.NewOAuth2ClientCredentialsAuthenticator(
		"https://api.example.com", "client-id", "client-secret", "https://auth.example.com/token", nil).
		WithClientAuthMethod(oauth.ClientAuthMethodBasic)
}
```

## Servers

If the OpenAPI spec defines multiple servers, the generated package exposes each as a `*ServerConfiguration` variable (e.g., `Server0`, `Server1`, ...) plus an `AllServers` slice. A server the spec gives a name is also found by that name with `ServerByName("name")`, which fails with `ErrUnknownServer` when no server has the name. Pass the desired server's URL to the client:

```go file
import "zitadelclient/pkg"

func newClient() (*zitadelclient.Client, error) {
	url, err := zitadelclient.Server0.URL(nil)
	if err != nil {
		return nil, err
	}

	return zitadelclient.NewClientWithToken(url, "your-token", nil)
}
```

## Testing

The `Authenticator` interface is the seam for tests: substitute a fake authenticator that returns a known header map, and assert your code calls the API the way you expect.

```go file
import "zitadelclient/pkg"

type fakeAuth struct{}

func (fakeAuth) Host() string { return "https://api.example.com" }
func (fakeAuth) AuthHeaders() map[string]string {
	return map[string]string{"Authorization": "Bearer test-token"}
}
func (fakeAuth) QueryParams() map[string]string  { return nil }
func (fakeAuth) CookieParams() map[string]string { return nil }

func newClient() *zitadelclient.Client {
	return zitadelclient.NewClient(fakeAuth{}, nil)
}
```

## Error Handling

Every failure the SDK produces satisfies the `OpenAPIException` interface, so one `errors.As` against it catches all of them. It has four direct kinds: `ApiException` (an HTTP response or a transport failure), `SerializationException` (a request or response body that cannot be encoded or decoded), `OAuth2ServerException` (the token endpoint answered with an error) and `OAuth2TokenException` (the token response was unusable). The last two surface from the first authenticated call, so they are siblings of `ApiException`, not subtypes of it: an `ApiException` branch alone lets them escape. The error hierarchy is:

- `OpenAPIException` (root interface)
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

```go file
import (
	"context"
	"errors"
	"fmt"

	"zitadelclient/pkg"
	opts "zitadelclient/pkg/options"
)

func getApplicationOrReport(ctx context.Context, client *zitadelclient.Client, projectId string, applicationId string, options *opts.GetApplicationOptions) {
	_, err := client.Applications.GetApplication(ctx, projectId, applicationId, options)
	var notFound *zitadelclient.NotFoundException
	var clientErr *zitadelclient.ClientException
	var serverErr *zitadelclient.ServerException
	var apiErr *zitadelclient.ApiException
	var root zitadelclient.OpenAPIException
	if errors.As(err, &notFound) {
		fmt.Printf("Not found: %s\n", notFound.Error())
	} else if errors.As(err, &clientErr) {
		fmt.Printf("Client error %d: %s\n", clientErr.StatusCode(), clientErr.Error())
	} else if errors.As(err, &serverErr) {
		fmt.Printf("Server error: %s\n", serverErr.Error())
	} else if errors.As(err, &apiErr) {
		fmt.Printf("API error %d: %s\n", apiErr.StatusCode(), apiErr.Error())
	} else if errors.As(err, &root) {
		fmt.Printf("SDK error: %s\n", root.Error())
	}
}
```

## Configuration

### Custom Transport Options

```go file
import "zitadelclient/pkg"

func newClient(authenticator zitadelclient.Authenticator) (*zitadelclient.Client, error) {
	timeout := 5000
	transport, err := zitadelclient.NewTransportOptionsBuilder().
		Proxy("http://proxy:3128").
		Timeout(&timeout).
		Build()
	if err != nil {
		return nil, err
	}

	return zitadelclient.NewClient(authenticator, transport), nil
}
```

### Retries

A request is retried up to `MaxRetries` times (default 2; `MaxRetries(0)` disables retries) after a network error that happened before a response and after a 408, 409, 429 or 5xx (not 501) response. The wait starts at 0.5 seconds, doubles up to 8 seconds, loses up to 25% to jitter and is replaced by a `Retry-After` header (seconds or an HTTP date, at most 60 seconds). The retries never extend the end-to-end `Timeout`, a cancelled context stops them, and every retry rebuilds the headers, authentication included. A request whose body is a single-use `BodySource`, or a multipart body with a single-use file part, is sent once and never retried. `WithShouldRetry` in the per-call options is given each failed attempt and the decision of the SDK, and its answer decides for that call. An operation whose document sets `x-fern-retries` with `disabled: true` is sent once.

```go file
import "zitadelclient/pkg"

func newTransport() (*zitadelclient.TransportOptions, error) {
	return zitadelclient.NewTransportOptionsBuilder().
		MaxRetries(0).
		Build()
}
```

`zitadelclient.WithClock(clock)`, a client option passed to any `NewClient` constructor, injects the clock the SDK reads time from and waits on: a `Clock` (by default the system clock) that supplies the time for token expiry, `Retry-After` dates and call deadlines, and the waits for retries and reconnects. A test passes a clock it moves forward itself, so nothing waits in real time. A call hook reads the same clock as `CallInfo.Clock`. `zitadelclient.NewTransportOptionsBuilder().Jitter(false)` turns off the random jitter on retry waits, which is on by default, so each wait is exactly the computed delay.

A 401 on an OAuth2 or OpenID Connect request calls `InvalidateRefusedToken` on the authenticator with the token that request carried, so a newer token that another call has fetched is kept, or `InvalidateAccessToken` when the request carried no Bearer token (the refresh token is kept), and replays the request once; a second 401 is an `UnauthorizedException`.

### Streaming

An operation whose success response is binary (an octet stream, an image, `type: string, format: binary`) returns a `ByteStream` instead of the whole body in memory, so a large download never has to fit in memory. The call returns as soon as the response headers arrive, and the body is read as you consume it. A `ByteStream` has the status code, the lower-cased headers and an idempotent `Close()` that aborts the connection instead of draining it, so close it when you stop early (`defer stream.Close()`). `ReadAll()` reads the rest into memory and leaves the stream closed.

The call `timeout` covers the wait for the response headers and stops there. `IdleTimeout` (on `TransportOptionsBuilder`, default 60 seconds, `0` or `nil` disables it) bounds the gap between two reads of the body and raises `NetworkTimeoutException`. Retries, redirects, token refresh and the error contract apply up to the headers exactly as for a buffered call; a request is never retried after the first body byte, and a non-2xx status raises the usual typed error with its body read up to 64 KiB and never returns a stream. A connection reset, or a body that ends before its declared `Content-Length`, raises `StreamException`, a `NetworkException` with status 0. `client.Close()` cancels the streams that are still open, and their next read raises the closed-client error. A custom transport that does not implement `SendStreaming` fails a stream call with `ErrStreamingUnsupported` naming it, and its buffered calls keep working.

An operation whose request body is raw binary (`type: string, format: binary`) takes a `BodySource` instead of buffering the bytes, so a large upload never has to fit in memory. A `BodySource` is replayable, made with `BodyFromBytes(bytes)`, `BodyFromFile(path)`, `BodyFromReadSeeker(stream)` or `BodyFromFactory(factory)` (a factory that opens a fresh stream each time), or single use, made with `BodyFromReader(stream)` (a reader that can seek is replayable). The body is sent as it is read: a known length (bytes, a file, or a length you pass with `WithLength`) goes out as `Content-Length` and an unknown length is sent chunked. A replayable body is read again for a retry after a 5xx, a 429 or a network error and for a 307 or 308 redirect. A single-use body is never retried, so the original error is raised unchanged, and a 307 or 308 is refused with `Refusing to replay a streamed request body`; it is never buffered to make a replay possible. The SDK never closes a stream you pass to `BodyFromReader` and closes the streams it opens itself from a file or a factory. It is replayed for a retry or a redirect only when every file part is replayable. A 401 that refreshes the token follows the same rule, and an event stream request with a single-use body is never reconnected. A multipart file part is a `*BodySource` too, and it is streamed: the parts are sent in order and each file part is read from its source as the body is sent, never held whole in memory, with `Content-Length` when every part's length is known and chunked otherwise. A multipart body is sent again for a retry, a redirect or a token refresh only when every file part is replayable.

An operation whose success response is JSON Lines (`application/x-ndjson`, `application/jsonl`, `application/jsonlines`), a JSON text sequence (`application/json-seq`, or a `+json-seq` type such as `application/geo+json-seq`) or server-sent events (`text/event-stream`) has no buffered method. It has a `<operation>Stream` method that takes the operation's parameters, its options object and the call options, and returns a `*JsonLinesStream[T]` of the schema type or a `*SseStream[T]` of `ServerSentEvent[T]` (`ID`, `Event`, `Data`, `Retry` and the `Raw` data text; `T` is the schema of the `data`, or a string). Range over its `All()` method, and close it when you stop early. A JSON Lines line or JSON sequence record that does not decode or is `null`, and a line or event longer than `WithMaxEventBytes` (1 MiB), raise `SerializationException` and end the stream. A JSON sequence record starts with the RS byte (0x1E) and may span lines; a body with no RS byte is an error naming record 1.

An event stream reconnects when the connection ends, fails or stays silent for the idle timeout: it asks again with fresh headers and `Last-Event-ID`, waits the server's `retry` value or `WithReconnectDelay` (1 second, doubling to 30 seconds with jitter), and raises the last failure after `WithMaxReconnects` failures in a row without an event (5; 0 for a request with a body; `-1` is unlimited). It never reconnects after a 204, a status other than 408, 429 and 5xx, a response that is not `text/event-stream`, a cancellation or `client.Close()`. An event named `error` raises `ApiException` with the response status and the data as its body, and a comment line such as a heartbeat counts as activity for the idle timeout. The generator option `sseTerminator` names a data value (such as `[DONE]`) that ends the stream and is not delivered. The call options `WithIdleTimeout` and `WithLastEventID` also apply.

### Pagination

An operation that returns a list one page at a time has a `<operation>Pages` method next to its plain method. It takes the same parameters in the same order and returns a `*Paginator[T, C]`, where `T` is the item type and `C` is the type of the cursor parameter. The method sends no request: the first request goes out when you first read an item or a page, and each next request goes out only when you ask for more, so stopping early sends nothing further and leaves nothing to close. Range over `Items()` for the items, or over `Pages()` for `*Page[T, C]` values with `Items`, `NextCursor` and `Result`, an `ApiResult` that holds the status, the headers, the raw body and the decoded body of the page, so the status and headers stay reachable. Iterating again starts again from the starting position.

```go file
import (
	"context"
	"fmt"

	"zitadelclient/pkg"
	opts "zitadelclient/pkg/options"
)

func listEverything(ctx context.Context, client *zitadelclient.Client, projectId string, options *opts.ListBrandingOptions) error {
	list := client.Branding.ListBrandingPages(ctx, projectId, options)
	for item, err := range list.Items() {
		if err != nil {
			return err
		}
		fmt.Println(item)
	}
	for page, err := range list.Pages() {
		if err != nil {
			return err
		}
		fmt.Println(len(page.Items), "items, status", page.Result.StatusCode)
	}
	return nil
}
```

The cursor you pass to the method is the starting position, and the next cursor of a page resumes the list: pass it as the starting cursor of a new call. The page size and every other parameter, option and header are repeated unchanged on each page request, and each page is an ordinary call with its own retries, timeout, redirects, authentication and redaction. An error on a later page is yielded from the read that needed it, after the items of the earlier pages were delivered, and ends the iteration; the SDK never skips a page. A list ends when the next cursor is absent, `nil` or empty, and an empty page with a next cursor continues. A page that returns the cursor that was just sent yields a `PaginationException`, a direct child of `OpenAPIException`, after its items were delivered, instead of looping. There is no total limit and no collect-all: break out of the loop.

How each style ends and resumes: an id list passes the `last_id` or `next_cursor` of each page as the starting cursor of the next request and ends when a declared `has_more` is false. An offset list starts at the offset you pass, sends the offset past the items it received on each next request, and ends on an empty page or when a declared `has_more` is false. A page-number list sends the page you pass, or none, and then asks for the page after each one, and ends on an empty page or when a declared `has_more` is false. A next URL list takes the URL in the body of each page, follows it only within the origin of the client, and ends when the property is absent, `null` or empty. A cursor, offset or page that does not advance raises `PaginationException` as a token cursor does.

A list that is followed by a `Link` header (`rel="next"`, RFC 8288) takes the next URL from the header of each response. A next URL that leaves the scheme, host or port of the client is refused with `PaginationException` and nothing, no credentials either, is sent to it; such a method has no starting cursor, so it cannot resume.

A list whose page body carries the next URL in a property (a next URL list) is followed in the same way as a `Link` list: the URL is taken from the body of each response, a next URL that leaves the scheme, host or port of the client is refused with `PaginationException`, nothing is sent to it, and such a method cannot resume from a saved position.

The generator finds a paged operation by its names and shape. The operation must be a GET with one JSON 2xx response, and it must match exactly one of these styles. A token cursor is one query parameter among `cursor`, `after`, `page_token`, `next_token`, `continuation_token` and `marker`, paired with a next-cursor property among `next_cursor`, `next_page_token`, `next_token`, `next_marker`, `next_continuation_token`, `continuation_token` and `next` of the same type. An id cursor is one query parameter among `starting_after`, `after_id` and `after`, paired with a boolean `has_more` and a string `last_id` or `next_cursor` property. A `Link` list has a `Link` header declared on the response. An offset list has an `offset` query parameter with a `limit`, and a page-number list has a `page` query parameter with one of `per_page`, `page_size`, `size` or `limit`. A next URL list has no cursor parameter and a string property with `format: uri` or `uri-reference`, or one named `next_url`, `next_uri`, `nextlink` or `next_link`, that is optional or nullable. An operation that matches more than one style is ambiguous, and one that is streamed is never paged; either keeps only its plain method, and the generation log names it and says why. The `x-fern-pagination` and `x-speakeasy-pagination` (cursor type) extensions are read as hints. The generator option `paginationOverrides` (a JSON object that maps an operation id to `none` or to `{style, requestParam, responseProperty, itemsProperty, hasMoreProperty}`, where the style is `token`, `link`, `id`, `offset`, `page` or `body`) wins over a hint and over inference, and `pagination=off` switches the feature off.

Pagination covers the token cursor, id cursor, offset, page number, `Link` header and next URL in the body styles. The override option and the vendor hints are as described in the readme.

### Custom HTTP client

```go file
import (
	"net/http"

	"zitadelclient/pkg"
)

func newTransport() (*zitadelclient.TransportOptions, error) {
	httpClient := &http.Client{Transport: &http.Transport{}}
	return zitadelclient.NewTransportOptionsBuilder().
		HttpClient(httpClient).
		Build()
}
```

The SDK sends every request through your client (anything with a `Do(*http.Request)` method; `RoundTripper(rt)` wraps an `http.RoundTripper`) and never closes it. Combining it with `Proxy`, `CACertPath` or `VerifySsl(false)` fails at `Build()` with `ErrTransportConflict`.

### Cancellation

Every operation takes a `ctx context.Context` as its first parameter; cancelling it aborts the request and the error satisfies `errors.Is(err, context.Canceled)`. It is never reported as `NetworkTimeoutException`. `NewTransportOptionsBuilder().Context(ctx)` sets a client-level context, merged with the call context: cancelling it cancels every call of the client in flight and refuses the later ones. It covers a streamed body for its whole life: cancelling it while the body is open aborts the connection, and the next read returns the same error.

```go file
import (
	"context"
	"errors"
	"fmt"
	"time"

	"zitadelclient/pkg"
	opts "zitadelclient/pkg/options"
)

func getApplicationWithCancel(client *zitadelclient.Client, projectId string, applicationId string, options *opts.GetApplicationOptions) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		time.Sleep(time.Second)
		cancel()
	}()
	_, err := client.Applications.GetApplication(ctx, projectId, applicationId, options)
	if errors.Is(err, context.Canceled) {
		fmt.Println("cancelled")
	}
}
```

### Per-call options

The client option `WithDefaultQueryParams(map)` sets query parameters for every request; one the call sends itself wins.

Every operation, also one with no parameters and no security, takes `RequestOption` values as its last arguments: `WithTimeout(time.Duration)`, `WithHeaders(map[string]string)`, `WithMaxRetries(int)`, `WithShouldRetry(func(RetryInfo, bool) bool)`, `WithRawBody(map[string]any)`, `WithRawQuery(string)` and, for an operation with several request content types, `WithRequestContentType(string)`. `WithRawQuery` appends query text after the encoded query parameters exactly as written, for a parameter the specification does not declare; it may hold only URL query characters and complete percent-encodings, and anything else is refused before the request is sent. An option left out keeps the client's setting.

### Undocumented fields and endpoints

Send a field the document does not declare with `WithRawBody` in the per-call options: it is merged into the top level of a JSON object body after the documented properties, and a key with the name of a documented property replaces its value. Send a request to an endpoint the document does not describe with `Request` on the client: it goes through the same authentication, retries, hooks, timeout and errors as a documented call and returns the status, headers, raw body and decoded JSON of the response. An absolute URL gets the credential of the client only when its scheme, host and port are those of the base URL; `WithCredentialOrigins` allows other origins for one call.

```go file
import (
	"context"

	"zitadelclient/pkg"
)

func newExtraFields() zitadelclient.RequestOption {
	return zitadelclient.WithRawBody(map[string]any{"experimental": true, "tags": []string{"beta"}})
}

func callUndocumented(ctx context.Context, client *zitadelclient.Client) (any, error) {
	result, err := client.Request(ctx, "POST", "/v1/experimental", map[string]any{"verbose": true}, nil, map[string]any{"name": "rex"})
	if err != nil {
		return nil, err
	}
	if result.Data == nil {
		return nil, nil
	}
	return *result.Data, nil
}
```

### Request controls

- **Leave out a default header.** `WithOmitHeaders("X-Team")` sends one call as if neither the configuration nor the transport options held a default header of that name, in any case. A header you set on the call itself, and the credential, are still sent.
- **Call a URL the server returned.** `WithRequestURL(url)` runs an operation against an absolute `http` or `https` URL, such as a saved link or a delta link, and still returns its typed result. The URL takes the place of the base URL, the path and the documented query, so the path and query arguments of that call are not sent. The credential is sent only to the origin (scheme, host and port) of the base URL; your default headers are sent wherever the call goes. On a `...Pages` method the URL is the first page.
- **Build a request without sending it.** Every operation has an `...AsRequest` variant that returns a `BuiltRequest` with `Method`, `URL`, `Headers` and `Body`, for a batch or a sender of your own. It holds the credential, so do not log its headers. Nothing is sent, and the call hook is not called.
- **Read any response as a stream.** Every operation that returns a decoded body has a `...WithStreamingResponse` variant that returns a `*ByteStream` as soon as the headers arrive, with the body unread and undecoded. Close it when you are done.
- **Name an uploaded file.** `BodyFromFile("scan.pdf").WithFilename("invoice.pdf").WithContentType("application/pdf")` sets the filename and the media type of a multipart file part. Without them the part is sent under the name of its field.
- **Number the attempts.** `NewTransportOptionsBuilder().AttemptHeader("X-Attempt-Number")` sends the number of the attempt on every send, `1` for the first, so a server can tell a retry from a first attempt. It is off by default.
- **Compress request bodies.** `NewTransportOptionsBuilder().CompressRequests(true)` sends JSON, form and text bodies gzipped. Streamed and multipart bodies are sent as they are, and a body that a server refuses with 415 is sent once more uncompressed. It is off by default.

### Raw responses, timeouts and the request id

Every operation has a `...WithHTTPInfo` variant that returns an `ApiResult` with the status code, the headers, the raw body and the decoded data; it is the way to read a response header. `timeout` on the transport options is one end-to-end budget in milliseconds for the whole call (default 60000), and a call that exceeds it fails with `NetworkTimeoutException`. `NewTransportOptionsBuilder().InjectRequestID(true)` adds a unique `X-Request-ID` header to every request unless you set your own.

`NewTransportOptionsBuilder().IdempotencyHeader("Idempotency-Key")` (off by default) adds one generated key to every call whose method is not GET, HEAD, OPTIONS or TRACE; every retry of the call sends the same value, and a key you send yourself is kept.

### Cookie parameters

A cookie parameter is sent exactly as you give it when every character is a legal RFC 6265 cookie-octet: printable ASCII except space, double quote, comma, semicolon and backslash. A value with any other character fails with `ErrInvalidCookie` before any request is sent, so percent-encode such a value first. The SDK never encodes a cookie value for you.

### Closing the client

`client.Close()` closes the client, and closing it twice does nothing more. The client is marked closed at once, so a call that starts afterwards fails with `ErrClientClosed`. A call already in flight finishes, retries included, and the connections the SDK created are released when the last one ends. Streams that are still open are cancelled. The SDK never closes an `http.RoundTripper` you supplied.

### Response compression, logging and versioning

A compressed response is decoded for you, and [README.md](README.md) lists the encodings. The SDK logs nothing unless you add the logging hook; the README shows how, and lists the fields it writes. The package follows semantic versioning.

### Hooks and telemetry

One optional hook runs around every call: `zitadelclient.NewClientWithToken(host, token, nil, zitadelclient.WithCallHook(hook))` (or `NewConfigurationBuilder().CallHook(hook)`). `CallHook.Start(ctx, info, headers)` runs once per call after the headers are final and may edit them; it returns a `CallObserver` (or `nil`) whose `Finish(outcome)` runs exactly once with the status (`0` when no response arrived), the response headers (the zero value when none arrived; `Get` and `Values` read them), the error and the `Duration` of the call on the client's clock. An error from `Start` reaches the caller; a panic in `Finish` is recovered. An observer that also has a `Retry(info)` method (`RetryObserver`) is told of each retry before its wait with a `RetryInfo` (`Attempt`, `Delay`, `StatusCode`, `Error`). `ChainCallHooks(a, b)` starts in order and finishes in reverse. `otelhook.New()` (package `pkg/otelhook`) records one span, `http.client.request.count` and `http.client.request.duration` per call; it needs `go.opentelemetry.io/otel` in your module.

## API Methods

Every operation takes a `ctx context.Context` as its first parameter; cancelling it aborts the request (`errors.Is(err, context.Canceled)`), and `client.Close()` is graceful and idempotent: requests in flight finish and new ones return `ErrClientClosed`. Streams that are still open are cancelled. Each API group is exposed as a typed field on the client (e.g., `client.Applications`). API classes have methods that correspond to OpenAPI operations, accepting typed request parameters and returning typed response models.

## Models

Models are generated as Go structs in the `models` package.

```go file
import "zitadelclient/pkg/models"

func accept(m models.AddOriginResponse) models.AddOriginResponse {
	return m
}
```

## Binary / File Uploads

A raw binary request body is a `*BodySource` (see Streaming). Multipart file parameters are typed as `*BodySource` (`[]*BodySource` for a multi-file field), the same type as a raw binary body, and are streamed (see Streaming). A binary response body is returned as a `*ByteStream`, which is an `io.ReadCloser` (see Streaming).

## Comment Style

Never place a comment on the same line as code. Use block comments (`/* ... */`).

```good
/* This explains the logic */
x := 1
```

```bad
// This explains the logic
x := 1
```
