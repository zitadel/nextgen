# Zitadel NextGen SDK

Auto-generated Go SDK client for the Zitadel NextGen API.

## API information

- **License:** MIT (https://spdx.org/licenses/MIT.html)

## Requirements

- Go 1.26+
- [`gofumpt`](https://github.com/mvdan/gofumpt) — stricter formatter (superset of `gofmt`)
- [`golangci-lint`](https://golangci-lint.run/) — linter aggregator (the generated `.golangci.yml` runs its default linters: `errcheck`, `govet`, `ineffassign`, `staticcheck`, `unused`, over the generated sources as well)

## Installation

```bash
go get zitadelclient
```

## Usage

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

Cancel a single request through its context. Errors satisfy the `OpenAPIException` interface; `NetworkException` and `NetworkTimeoutException` mean no HTTP response arrived, and `TooManyRequestsException` is HTTP 429. See [SKILLS.md](SKILLS.md) for authentication, servers and error handling.

### Raw responses

Every operation has a `...WithHTTPInfo` variant returning an `*ApiResult[T]` with `StatusCode`, `Data`, `RawBody` and `Headers`. It is the way to read a response header: `Headers.Get(name)` returns one value (for `Set-Cookie`, the first line) and `Headers.Values(name)` returns every line of a repeated header. An operation whose success response declares headers also has an `options.<Operation>ResponseHeaders` type; `options.New<Operation>ResponseHeadersFrom(result.Headers)` reads them in their declared types. A 4xx, 5xx or default response that declares headers has its own `options.<Operation><Status>ResponseHeaders` type, where the status is the code (404), Client for 4XX, Server for 5XX or Default, read the same way from the error's response headers.

### Timeouts

`NewTransportOptionsBuilder().Timeout(&ms)` sets one end-to-end budget in milliseconds for the whole call: the connection, every redirect, every retry and the response body. A call that exceeds it fails with `NetworkTimeoutException`. The default is 60000 ms, and `nil` waits indefinitely.

`NewTransportOptionsBuilder().MaxResponseBytes(&n)` bounds a buffered response body to `n` bytes (off by default): a body that passes it, on the wire or once decompressed, fails with `ResponseTooLargeException` and is never retried. A streamed response is not bounded by it.

### Automatic retries

A failed request is retried automatically, up to `MaxRetries` times (default 2; `MaxRetries(0)` disables retries). The retry applies to a network error that happened before a response and to the statuses 408, 409, 429 and 500-599 except 501. The wait starts at 0.5 seconds, doubles up to 8 seconds and loses up to 25% to jitter; a `Retry-After` header (seconds or an HTTP date, capped at 60 seconds) replaces it. A `Retry-After-Ms` header (milliseconds, at most 60 seconds) is read before it, and an `X-Should-Retry` header of `true` or `false` overrides the status list for a status of 400 or more. The retries never extend the end-to-end `Timeout`: a wait that would outlast it ends the retries and the last failure is returned. Cancelling the context stops them. Every retry is a fresh request, so the authentication headers are applied again. A request whose body is a single-use `BodySource`, or a multipart body with a single-use file part, is sent once and never retried.

`WithShouldRetry` in the per-call options decides for one call. It is given the failed attempt (a `RetryInfo`) and whether the SDK would send it again, and its answer replaces that decision: `false` stops, `true` retries a status or a dropped connection the SDK would not retry. It is asked only while a retry is still possible, so `MaxRetries`, the timeout and a single-use body keep their limits, and it is not asked after a timeout or for a 401, which the credential renewal answers. A panic in it is not recovered. An operation whose document turns retries off (`x-fern-retries` with `disabled: true`) is sent once, whatever the options say.

```go file
import "zitadelclient/pkg"

func newTransport() (*zitadelclient.TransportOptions, error) {
	return zitadelclient.NewTransportOptionsBuilder().
		MaxRetries(5).
		Build()
}
```

`zitadelclient.WithClock(clock)`, a client option passed to any `NewClient` constructor, injects the clock the SDK reads time from and waits on: a `Clock` (by default the system clock) that supplies the time for token expiry, `Retry-After` dates and call deadlines, and the waits for retries and reconnects. A test passes a clock it moves forward itself, so nothing waits in real time. A call hook reads the same clock as `CallInfo.Clock`. `zitadelclient.NewTransportOptionsBuilder().Jitter(false)` turns off the random jitter on retry waits, which is on by default, so each wait is exactly the computed delay.

### Idempotency key

Name an idempotency header in the transport options and the SDK adds one generated key to every call whose method is not GET, HEAD, OPTIONS or TRACE. The key is made once per call and every retry sends the same value. A key you send yourself, in the default or the per-call headers, is kept and repeated the same way. The option is `NewTransportOptionsBuilder().IdempotencyHeader("Idempotency-Key")`, and it is off by default.

### Expired tokens

When an OAuth2 or OpenID Connect call is answered with 401, the cached access token is dropped (the refresh token is kept) and the request is sent once more with fresh headers. A second 401 is reported as `UnauthorizedException`. A single-use body, or a multipart body with a single-use file part, is not sent again. API key, basic and bearer authenticators never send a request again unless a challenge callback gives new credentials, and a call that carries its own `Authorization` header is never sent again.

### Saving and revoking a token

An OAuth2 or OpenID Connect authenticator keeps its token in memory. To use it again in a later process, save the token that `SetTokenListener` hands you after every grant and refresh, and give it to `RestoreToken` before the first call. `SetTokenParams` adds parameters such as `audience` to every token request. `RevokeToken` ends the token at the revocation URL of the server (RFC 7009) and forgets it, for a sign-out. The URL is the argument of the call, or else the one set with `SetRevocationURL`, which starts as the `x-revocation-url` of the security scheme; with neither, the call fails and nothing is sent. A refused revocation keeps the token, so the call can be repeated.

### Step-up authentication

An API can refuse a call and say what would make it succeed: `insufficient_user_authentication` asks the user to sign in again, with a stronger method or more recently (RFC 9470), and `insufficient_scope` asks for a token with more scopes (RFC 6750). Set a challenge callback on the authenticator to answer it. The callback is given the challenge of the `WWW-Authenticate` header, the description of the call and a client for the authorization server. When it returns an authenticator, the SDK sends the call once more with those credentials and keeps them for later calls. When it returns nothing, the caller gets the error of the API.

```go file
import (
	"context"

	"zitadelclient/pkg"
	"zitadelclient/pkg/auth"
)

// Your own sign-in: it sends the user to the authorization server and returns the new access token.
type SignIn func(ctx context.Context, acrValues string, maxAge *int, scope string) (string, error)

func newStepUpClient(host, token string, signIn SignIn) (*zitadelclient.Client, error) {
	authenticator, err := auth.NewBearerAuthenticator(host, token)
	if err != nil {
		return nil, err
	}
	authenticator.SetChallengeCallback(func(ctx context.Context, challenge auth.AuthenticationChallenge, call zitadelclient.CallInfo, authServer *auth.AuthServerClient) (auth.Authenticator, error) {
		// Any other challenge keeps its error.
		if challenge.Error != "insufficient_user_authentication" && challenge.Error != "insufficient_scope" {
			return nil, nil
		}
		newToken, err := signIn(ctx, challenge.AcrValues, challenge.MaxAge, challenge.Scope)
		if err != nil {
			return nil, err
		}
		return auth.NewBearerAuthenticator(host, newToken)
	})
	return zitadelclient.NewClientWithAuthenticator(authenticator, nil), nil
}
```

Calls that meet the same challenge at the same time wait for one run of the callback and share its answer, and the time it takes does not count against the timeout of the call. An error it raises reaches the caller. A call is sent again once at most, and never when its body can be sent only once or when it carries its own `Authorization` header. When the API later refuses the new credentials with 401 and the callback returns nothing, the authenticator goes back to its own. The callback must not use the client it answers for.

### Client-initiated backchannel authentication (CIBA)

With CIBA the user approves a sign-in on another device, such as a phone, while the call waits. The SDK has no authenticator for it, because an OpenAPI document cannot describe it, but a challenge callback is enough to build one. The callback below asks the authorization server to contact the user, then polls the token endpoint at the pace the server sets and returns the new token. Set it on the authenticator as in the section above. The client it is given posts forms over the transport of the SDK, with its proxy, TLS and timeout settings, sends each form once and raises the OAuth 2 server error for a refusal. The recipe waits through the call, so a test can replace the wait.

```go file
import (
	"context"
	"errors"
	"fmt"
	"time"

	"zitadelclient/pkg"
	"zitadelclient/pkg/auth"
)

func backchannelSignIn(host, backchannelURL, tokenURL, clientID, clientSecret, loginHint string) auth.ChallengeCallback {
	return func(ctx context.Context, challenge auth.AuthenticationChallenge, call zitadelclient.CallInfo, authServer *auth.AuthServerClient) (auth.Authenticator, error) {
		// Any other challenge keeps its error.
		if challenge.Error != "insufficient_user_authentication" {
			return nil, nil
		}

		// Ask the authorization server to contact the user.
		request := map[string]string{
			"client_id":       clientID,
			"client_secret":   clientSecret,
			"login_hint":      loginHint,
			"scope":           "openid",
			"binding_message": "Approve " + call.OperationID,
		}
		if challenge.AcrValues != "" {
			request["acr_values"] = challenge.AcrValues
		}
		started, err := authServer.PostForm(ctx, backchannelURL, request)
		if err != nil {
			return nil, err
		}

		// Poll the token endpoint until the user has answered.
		poll := map[string]string{
			"grant_type":    "urn:openid:params:grant-type:ciba",
			"auth_req_id":   fmt.Sprint(started["auth_req_id"]),
			"client_id":     clientID,
			"client_secret": clientSecret,
		}
		interval := 5 * time.Second
		if seconds, ok := started["interval"].(float64); ok {
			interval = time.Duration(seconds) * time.Second
		}
		for {
			if err := call.Clock.Sleep(ctx, interval); err != nil {
				return nil, err
			}
			token, err := authServer.PostForm(ctx, tokenURL, poll)
			if err == nil {
				return auth.NewBearerAuthenticator(host, fmt.Sprint(token["access_token"]))
			}
			var refusal *zitadelclient.OAuth2ServerException
			if !errors.As(err, &refusal) {
				return nil, err
			}
			switch refusal.Code() {
			case "slow_down":
				// The server asks for five more seconds between two polls.
				interval += 5 * time.Second
			case "expired_token":
				// The user did not answer in time, so the caller gets the error of the API.
				return nil, nil
			case "authorization_pending":
			default:
				// Any other refusal, such as access_denied, reaches the caller.
				return nil, err
			}
		}
	}
}
```

### Request id

The SDK sends no request id by default. `NewTransportOptionsBuilder().InjectRequestID(true)` adds a unique `X-Request-ID` header to every request unless you set your own (header names are matched case-insensitively). Quote it when you report a problem with a call.

### Cancellation

Every operation takes a `ctx context.Context` as its first parameter.
Cancelling it aborts the request, and the error satisfies
`errors.Is(err, context.Canceled)`; it is distinct from the
`NetworkTimeoutException` raised when the transport timeout elapses.
`NewTransportOptionsBuilder().Context(ctx)` sets a client-level context, merged
with the call context: cancelling it cancels every call of the client in flight
and refuses the later ones. It covers a streamed body for its whole life:
cancelling it while the body is open aborts the connection, and the next read
returns the same error. `Close()` cancels
only the streams that are still open: it is graceful otherwise, so a request in
flight finishes.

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

### Custom HTTP client

`TransportOptionsBuilder.HttpClient(doer)` accepts anything with a
`Do(*http.Request) (*http.Response, error)` method (an `*http.Client`
qualifies) and `TransportOptionsBuilder.RoundTripper(rt)` wraps your
`http.RoundTripper`. The SDK keeps its defaults on top (user agent, headers,
timeout and, around a RoundTripper or an `*http.Client`'s transport, its
redirect policy) and never closes what you supply. Combining a supplied
transport with `Proxy`, `CACertPath` or `VerifySsl(false)` is rejected by
`Build()` with `ErrTransportConflict`: configure those on your own transport.

### Testing your code

Every API group has an interface (`ApplicationsApiInterface`) and the client has one (`Client`, a struct whose group fields are typed as those interfaces), so a test can replace the SDK with a hand-written fake: no mocking library, no network.

```go file
import "zitadelclient/pkg"

// Code under test takes the group interface, never the generated struct.
func use(api zitadelclient.ApplicationsApiInterface) {}

// The fake embeds the interface, so only the operations you fake are written.
type fakeApplicationsApi struct {
    zitadelclient.ApplicationsApiInterface
}

func example() {
    fake := fakeApplicationsApi{}
    use(fake)

    client := &zitadelclient.Client{ Applications: fake }
    defer client.Close() // a client of fakes holds no transport, so Close returns nil
    _ = client.Applications
}
```

A new operation in the API adds a method to the interface, so a fake that implements the whole interface stops compiling after you regenerate; embed the interface so only the operation you fake is written.

### Per-call options

Every operation takes any number of `RequestOption` values as its last arguments, including an operation with no parameters and no security, which has no options struct of its own: `WithTimeout` (one end-to-end budget of at least one millisecond, retries included), `WithHeaders` (they replace a default header of the same name) and `WithMaxRetries` (at least 0; `0` turns retrying off for the call). `WithRawBody` adds fields the specification does not declare to a JSON object body (see below). `WithRawQuery` appends query text after the encoded query parameters exactly as written, for a parameter the specification does not declare; it may hold only URL query characters and complete percent-encodings, and anything else is refused before the request is sent. An operation that declares several request content types also takes `WithRequestContentType`. An option you leave out keeps the client's setting.

```go file
import (
	"time"

	"zitadelclient/pkg"
)

func newCallOptions() []zitadelclient.RequestOption {
	return []zitadelclient.RequestOption{
		zitadelclient.WithTimeout(2 * time.Second),
		zitadelclient.WithHeaders(map[string]string{"X-Trace": "abc"}),
		zitadelclient.WithMaxRetries(0),
		zitadelclient.WithRawQuery("trace=1"),
	}
}
```

Pass them with `callOptions...` after the other arguments of any operation. A client built around your own `ApiClient` never retries, and that client owns its timeout, so for it a per-call timeout only bounds the call's context.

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

### Hooks and telemetry

One optional hook runs around every operation call. It can edit the request headers before the send and observe the status or the error afterwards, and it does nothing when none is set. It runs once per call, however many sends happen inside it (retries, the one replay after a `401`), once for the plain and the `WithHTTPInfo` variant alike, and also when you supply your own transport.

```go file
import (
	"context"
	"fmt"

	"zitadelclient/pkg"
)

type timing struct {
    operation string
}

func (t timing) Finish(outcome zitadelclient.CallOutcome) {
    fmt.Println(t.operation, outcome.StatusCode, outcome.Duration)
}

func newHooked() (*zitadelclient.Client, error) {
    hook := zitadelclient.CallHookFunc(func(ctx context.Context, info zitadelclient.CallInfo, headers map[string]string) (zitadelclient.CallObserver, error) {
        headers["X-Caller"] = "billing"
        return timing{operation: info.OperationID}, nil
    })
    return zitadelclient.NewClientWithToken("https://api.example.com", "your-token", nil, zitadelclient.WithCallHook(hook))
}
```

`Start(ctx, info, headers)` runs after the headers are final (defaults, operation headers, per-call headers, authentication, cookies and the propagated trace context), so it can read and replace any of them; reuse the spelling a header already has. A header it sets is on every send of the call. `info` carries `OperationID` (as written in the spec), `Method`, `URLTemplate`, `URL` (without query string and fragment), `ServerAddress` and `Clock` (the clock the client was built with). It returns the observer to call when the call ends, or `nil`. `Finish(outcome)` runs exactly once on every way the call can end, with `StatusCode` (`0` when no response arrived), the response `Headers` (the zero value when no response arrived; `Get` joins the repeated lines of a header except `Set-Cookie`, which gives its first line, and `Values` returns every line, with each `Set-Cookie` line kept as its own row), the `Error` the caller receives (`nil` on success) and the `Duration` of the call on the client's clock, from just after `Start` returns to the moment the outcome is known (before `Finish` runs), retries and waits included. An error returned by `Start` reaches the caller unchanged, nothing is sent and `Finish` is not called; a panic in `Finish` is recovered. The hook never changes the result or the error of the call. Combine several hooks with `ChainCallHooks(first, second)`: they start in the order given and finish in the reverse order. The hook is also set with `NewConfigurationBuilder().CallHook(hook)`.

`otelhook.New()` in the package `pkg/otelhook` is the hook that records one span, one request count and one duration histogram per call with the OpenTelemetry API. Add `go.opentelemetry.io/otel` to your module (the SDK core does not import it), then pass `otelhook.New()` for the global providers or `otelhook.New(otelhook.WithTracerProvider(tp), otelhook.WithMeterProvider(mp))` for your own.

```go file
import (
	"zitadelclient/pkg"
	"zitadelclient/pkg/otelhook"
)

func newTraced() (*zitadelclient.Client, error) {
	return zitadelclient.NewClientWithToken("https://api.example.com", "your-token", nil, zitadelclient.WithCallHook(otelhook.New()))
}
```

The span is named with the operation id, has kind client and carries `http.request.method`, `url.template`, `server.address`, `http.response.status_code` (only when a response arrived) and `error.type` (only on failure: the status code for a status of 400 or more, otherwise `timeout`, `network_error`, `serialization_error`, `cancelled` or `_OTHER`). The counter `http.client.request.count` (unit `{request}`) and the histogram `http.client.request.duration` (unit `s`) carry the same attributes; the histogram's own count equals the request count. The instrumentation scope is the published package name and the SDK version. The hook writes `traceparent` itself, so it names the client span as its parent. No attribute carries a query string, a header value or a credential.

#### Retry notifications

The observer a hook returns can also take a retry notification. It is called before each wait with the number of the attempt that failed, the wait, the status code (0 when no response arrived) and the error. The number of attempts of a call is one more than the number of notifications. In Go it is the method `Retry(info)` of `RetryObserver`, a `CallObserver` that also has that method; `info` is a `RetryInfo` with `Attempt`, `Delay`, `StatusCode` and `Error`.

### Operation metadata

Every operation carries what the specification says about it: the operation id, the HTTP method, the path template, the tags, the summary, the deprecated flag, the security requirements (the schemes and scopes of each alternative) and the vendor extensions (`x-...`), each value as JSON text.

- **Call hook.** The call information that a hook is told holds these values: `OperationID`, `Method`, `URLTemplate`, `Tags`, `Summary`, `Deprecated`, `Security` and `Extensions`.
- **Documentation.** The documentation comment of every operation method shows its tags, deprecation, security and extensions.
- **Annotation.** Go cannot carry an annotation on a method, so the metadata is in the call information and the documentation only.

To refuse the calls of operations with a tag such as `unsafe`, add a hook that returns an error when the call starts. Nothing is sent, and the caller receives the error.

```go file
import (
	"context"
	"fmt"
	"slices"

	"zitadelclient/pkg"
)

func newRefusing() (*zitadelclient.Client, error) {
	refuseUnsafe := zitadelclient.CallHookFunc(func(_ context.Context, info zitadelclient.CallInfo, _ map[string]string) (zitadelclient.CallObserver, error) {
		if slices.Contains(info.Tags, "unsafe") {
			return nil, fmt.Errorf("%s is tagged unsafe", info.OperationID)
		}
		return nil, nil
	})
	return zitadelclient.NewClientWithToken("https://api.example.com", "your-token", nil, zitadelclient.WithCallHook(refuseUnsafe))
}
```

### Operations and OAuth scopes

Each operation is listed with the OAuth scopes its security requirement declares. An operation whose accepted schemes name no scope lists none, and sends the scopes the authenticator is configured with.

`REFERENCE.md` has an example of every operation.

| Operation | Method and path | OAuth scopes |
| --- | --- | --- |
| `GetApplication` | `GET /projects/{project_id}/applications/{application_id}` | `application.read` of `oauth2` |
| `GetApplicationRevision` | `GET /projects/{project_id}/applications/revisions/{revision_id}` | `application.read` of `oauth2` |
| `PublishApplication` | `POST /projects/{project_id}/applications` | `application.write` of `oauth2` |
| `QueryApplications` | `POST /projects/{project_id}/applications/query` | `application.read` of `oauth2` |
| `RotateApplicationClientSecret` | `POST /projects/{project_id}/applications/{application_id}/client_secret/rotate` | `application.write` of `oauth2` |
| `CreateAuthAttempt` | `POST /projects/{project_id}/auth_attempts` | `auth_attempt.write` of `oauth2` |
| `CreateAuthAttemptChallenge` | `POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges` | `auth_attempt.write` of `oauth2` |
| `CreateAuthAttemptHandoff` | `POST /projects/{project_id}/auth_attempts/{attempt_id}/handoff` | `auth_attempt.write` of `oauth2` |
| `GetAuthAttempt` | `GET /projects/{project_id}/auth_attempts/{attempt_id}` | `auth_attempt.read` of `oauth2` |
| `VerifyAuthAttemptChallenge` | `POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify` | `auth_attempt.write` of `oauth2` |
| `GetBranding` | `GET /projects/{project_id}/branding/{branding_id}` | `branding.read` of `oauth2` |
| `ListBranding` | `GET /projects/{project_id}/branding` | `branding.read` of `oauth2` |
| `PublishBranding` | `POST /projects/{project_id}/branding` | `branding.write` of `oauth2` |
| `GetConnection` | `GET /projects/{project_id}/connections/{connection_id}` | `connection.read` of `oauth2` |
| `GetConnectionRevision` | `GET /projects/{project_id}/connections/revisions/{revision_id}` | `connection.read` of `oauth2` |
| `ListConnectionRevisions` | `GET /projects/{project_id}/connections/{connection_id}/revisions` | `connection.read` of `oauth2` |
| `PublishConnection` | `POST /projects/{project_id}/connections` | `connection.write` of `oauth2` |
| `QueryConnections` | `POST /projects/{project_id}/connections/query` | `connection.read` of `oauth2` |
| `GetDelegation` | `GET /projects/{project_id}/delegations/{delegation_id}` | `delegation.read` of `oauth2` |
| `QueryDelegations` | `POST /projects/{project_id}/delegations/query` | `delegation.read` of `oauth2` |
| `RevokeDelegation` | `POST /projects/{project_id}/delegations/{delegation_id}/revoke` | `delegation.delete` of `oauth2` |
| `CreateDeployment` | `POST /projects/{project_id}/deployments` | `deployment.write` of `oauth2` |
| `GetDeployment` | `GET /projects/{project_id}/deployments/{deployment_id}` | `deployment.read` of `oauth2` |
| `ListDeploymentVariables` | `GET /projects/{project_id}/deployments/{deployment_id}/variables` | `deployment.read`, `variable.read` of `oauth2` |
| `ListDeployments` | `GET /projects/{project_id}/deployments` | `deployment.read` of `oauth2` |
| `RollbackDeployment` | `POST /projects/{project_id}/deployments/{deployment_id}/rollback` | `deployment.write` of `oauth2` |
| `GetEvent` | `GET /projects/{project_id}/events/{event_id}` | `events.read` of `oauth2` |
| `ListEvents` | `GET /projects/{project_id}/events` | `events.read` of `oauth2` |
| `GetFlowDefinition` | `GET /projects/{project_id}/flow_definitions/{flow_definition_id}` | `flow_definition.read` of `oauth2` |
| `ListFlowDefinitions` | `GET /projects/{project_id}/flow_definitions` | `flow_definition.read` of `oauth2` |
| `PublishFlowDefinition` | `POST /projects/{project_id}/flow_definitions` | `flow_definition.write` of `oauth2` |
| `CreateFlow` | `POST /projects/{project_id}/flows` | none |
| `GetFlowStep` | `GET /projects/{project_id}/flows/{flow_id}` | none |
| `SubmitFlowStep` | `POST /projects/{project_id}/flows/{flow_id}/submit` | none |
| `AcceptInvitation` | `POST /platform/invitations/accept` | `role_assignment.create` of `oauth2` |
| `CancelInvitation` | `DELETE /projects/{project_id}/invitations/{invitation_id}` | `role_assignment.delete` of `oauth2` |
| `CreateInvitation` | `POST /projects/{project_id}/invitations` | `role_assignment.create` of `oauth2` |
| `GetInvitation` | `GET /projects/{project_id}/invitations/{invitation_id}` | `role_assignment.read` of `oauth2` |
| `ListInvitations` | `GET /projects/{project_id}/invitations` | `role_assignment.read` of `oauth2` |
| `LookupInvitation` | `POST /platform/invitations/lookup` | `role_assignment.read` of `oauth2` |
| `RejectInvitation` | `POST /platform/invitations/reject` | `role_assignment.create` of `oauth2` |
| `GetOAuthSettings` | `GET /projects/{project_id}/oauth_settings/{oauth_settings_id}` | `oauth_settings.read` of `oauth2` |
| `AddPlatformOrigin` | `POST /platform/origins` | `origin.write` of `oauth2` |
| `BuildPlatformRelease` | `POST /platform/releases/build` | `release.write` of `oauth2` |
| `CreatePlatformAdmin` | `POST /platform/admins` | none |
| `CreatePlatformAuthAttempt` | `POST /platform/auth_attempts` | `auth_attempt.write` of `oauth2` |
| `CreatePlatformAuthAttemptChallenge` | `POST /platform/auth_attempts/{attempt_id}/challenges` | `auth_attempt.write` of `oauth2` |
| `CreatePlatformAuthAttemptHandoff` | `POST /platform/auth_attempts/{attempt_id}/handoff` | `auth_attempt.write` of `oauth2` |
| `CreatePlatformDeployment` | `POST /platform/deployments` | `deployment.write` of `oauth2` |
| `CreatePlatformFlow` | `POST /platform/flows` | none |
| `CreatePlatformRelease` | `POST /platform/releases` | `release.write` of `oauth2` |
| `DeletePlatformAdmin` | `DELETE /platform/admins/{user_id}` | none |
| `DeletePlatformVariable` | `DELETE /platform/variables/{variable_name}` | `variable.write` of `oauth2` |
| `EvaluatePlatformPolicy` | `POST /platform/policies/evaluate` | `policy.read` of `oauth2` |
| `GetPlatform` | `GET /platform` | `project.write` of `oauth2` |
| `GetPlatformApplication` | `GET /platform/applications/{application_id}` | `application.read` of `oauth2` |
| `GetPlatformApplicationRevision` | `GET /platform/applications/revisions/{revision_id}` | `application.read` of `oauth2` |
| `GetPlatformAuthAttempt` | `GET /platform/auth_attempts/{attempt_id}` | `auth_attempt.read` of `oauth2` |
| `GetPlatformBranding` | `GET /platform/branding/{branding_id}` | `branding.read` of `oauth2` |
| `GetPlatformConnection` | `GET /platform/connections/{connection_id}` | `connection.read` of `oauth2` |
| `GetPlatformConnectionRevision` | `GET /platform/connections/revisions/{revision_id}` | `connection.read` of `oauth2` |
| `GetPlatformDelegation` | `GET /platform/delegations/{delegation_id}` | `delegation.read` of `oauth2` |
| `GetPlatformDeployment` | `GET /platform/deployments/{deployment_id}` | `deployment.read` of `oauth2` |
| `GetPlatformEvent` | `GET /platform/events/{event_id}` | `events.read` of `oauth2` |
| `GetPlatformFlowDefinition` | `GET /platform/flow_definitions/{flow_definition_id}` | `flow_definition.read` of `oauth2` |
| `GetPlatformFlowStep` | `GET /platform/flows/{flow_id}` | none |
| `GetPlatformOAuthSettings` | `GET /platform/oauth_settings/{oauth_settings_id}` | `oauth_settings.read` of `oauth2` |
| `GetPlatformPolicy` | `GET /platform/policies/{policy_id}` | `policy.read` of `oauth2` |
| `GetPlatformPolicyRevision` | `GET /platform/policies/revisions/{revision_id}` | `policy.read` of `oauth2` |
| `GetPlatformRelease` | `GET /platform/releases/{release_id}` | `release.read` of `oauth2` |
| `GetPlatformSchema` | `GET /platform/schemas/{schema_id}` | `schema.read` of `oauth2` |
| `GetPlatformVariable` | `GET /platform/variables/{variable_name}` | `variable.read` of `oauth2` |
| `ListPlatformAdmins` | `GET /platform/admins` | `platform.read` of `oauth2` |
| `ListPlatformBranding` | `GET /platform/branding` | `branding.read` of `oauth2` |
| `ListPlatformConnectionRevisions` | `GET /platform/connections/{connection_id}/revisions` | `connection.read` of `oauth2` |
| `ListPlatformDeploymentVariables` | `GET /platform/deployments/{deployment_id}/variables` | `deployment.read`, `variable.read` of `oauth2` |
| `ListPlatformDeployments` | `GET /platform/deployments` | `deployment.read` of `oauth2` |
| `ListPlatformEvents` | `GET /platform/events` | `events.read` of `oauth2` |
| `ListPlatformFlowDefinitions` | `GET /platform/flow_definitions` | `flow_definition.read` of `oauth2` |
| `ListPlatformPolicies` | `GET /platform/policies` | `policy.read` of `oauth2` |
| `ListPlatformPolicyRevisions` | `GET /platform/policies/{policy_id}/revisions` | `policy.read` of `oauth2` |
| `ListPlatformPreviews` | `GET /platform/previews` | `deployment.read` of `oauth2` |
| `ListPlatformReleases` | `GET /platform/releases` | `release.read` of `oauth2` |
| `ListPlatformSchemas` | `GET /platform/schemas` | `schema.read` of `oauth2` |
| `ListPlatformVariables` | `GET /platform/variables` | `variable.read` of `oauth2` |
| `PublishPlatformApplication` | `POST /platform/applications` | `application.write` of `oauth2` |
| `PublishPlatformBranding` | `POST /platform/branding` | `branding.write` of `oauth2` |
| `PublishPlatformConnection` | `POST /platform/connections` | `connection.write` of `oauth2` |
| `PublishPlatformFlowDefinition` | `POST /platform/flow_definitions` | `flow_definition.write` of `oauth2` |
| `PublishPlatformPolicy` | `POST /platform/policies` | `policy.write` of `oauth2` |
| `PublishPlatformSchema` | `POST /platform/schemas` | `schema.write` of `oauth2` |
| `QueryPlatformApplications` | `POST /platform/applications/query` | `application.read` of `oauth2` |
| `QueryPlatformConnections` | `POST /platform/connections/query` | `connection.read` of `oauth2` |
| `QueryPlatformDelegations` | `POST /platform/delegations/query` | `delegation.read` of `oauth2` |
| `RemovePlatformOrigin` | `POST /platform/origins/remove` | `origin.delete` of `oauth2` |
| `RemovePlatformPreview` | `POST /platform/previews/remove` | `deployment.write` of `oauth2` |
| `RevokePlatformDelegation` | `POST /platform/delegations/{delegation_id}/revoke` | `delegation.delete` of `oauth2` |
| `RevokePlatformRelease` | `POST /platform/releases/{release_id}/revoke` | `release.write` of `oauth2` |
| `RollbackPlatformDeployment` | `POST /platform/deployments/{deployment_id}/rollback` | `deployment.write` of `oauth2` |
| `RotatePlatformApplicationClientSecret` | `POST /platform/applications/{application_id}/client_secret/rotate` | `application.write` of `oauth2` |
| `SetPlatformVariables` | `PATCH /platform/variables` | `variable.write` of `oauth2` |
| `SubmitPlatformFlowStep` | `POST /platform/flows/{flow_id}/submit` | none |
| `UpdatePlatform` | `PATCH /platform` | `project.write` of `oauth2` |
| `VerifyPlatformAuthAttemptChallenge` | `POST /platform/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify` | `auth_attempt.write` of `oauth2` |
| `CompleteMyPlatformPasskeyRegistration` | `POST /platform/users/me/passkeys/registrations/{registration_id}` | none |
| `CompletePlatformUserPasskeyRegistration` | `POST /platform/users/{user_id}/passkeys/registrations/{registration_id}` | `user.write` of `oauth2` |
| `CreateMyPlatformPasskeyRegistration` | `POST /platform/users/me/passkeys/registrations` | none |
| `CreatePlatformSession` | `POST /platform/sessions` | `session.write` of `oauth2` |
| `CreatePlatformTeam` | `POST /platform/teams` | `team.write` of `oauth2` |
| `CreatePlatformTeamMembership` | `POST /platform/teams/{team_id}/memberships` | `team_membership.create` of `oauth2` |
| `CreatePlatformUser` | `POST /platform/users` | `user.write` of `oauth2` |
| `CreatePlatformUserPasskeyRegistration` | `POST /platform/users/{user_id}/passkeys/registrations` | `user.write` of `oauth2` |
| `DeactivatePlatformTeam` | `DELETE /platform/teams/{team_id}` | `team.delete` of `oauth2` |
| `DeleteMyPlatformIdentityLink` | `DELETE /platform/users/me/identity_links/{identity_link_id}` | none |
| `DeleteMyPlatformPasskey` | `DELETE /platform/users/me/passkeys/{passkey_id}` | none |
| `DeletePlatformTeamMembership` | `DELETE /platform/teams/{team_id}/memberships/{user_id}` | `team_membership.delete` of `oauth2` |
| `DeletePlatformTeamRole` | `DELETE /platform/teams/{team_id}/memberships/{user_id}/role` | `team_membership.write` of `oauth2` |
| `DeletePlatformUser` | `DELETE /platform/users/{user_id}` | `user.delete` of `oauth2` |
| `DeletePlatformUserPasskey` | `DELETE /platform/users/{user_id}/passkeys/{passkey_id}` | `user.write` of `oauth2` |
| `ExchangePlatformHandoff` | `POST /platform/sessions/exchange` | `session.write` of `oauth2` |
| `GetMyPlatformPasswordState` | `GET /platform/users/me/password` | `user.read` of `oauth2` |
| `GetMyPlatformSession` | `GET /platform/sessions/me` | none |
| `GetMyPlatformSessionCsrfToken` | `GET /platform/sessions/me/csrf` | none |
| `GetMyPlatformUser` | `GET /platform/users/me` | `user.read` of `oauth2` |
| `GetMyPlatformUserSchema` | `GET /platform/users/me/schema` | `schema.read` of `oauth2` |
| `GetPlatformSession` | `GET /platform/sessions/{session_id}` | `session.read` of `oauth2` |
| `GetPlatformTeam` | `GET /platform/teams/{team_id}` | `team.read` of `oauth2` |
| `GetPlatformTeamRole` | `GET /platform/teams/{team_id}/memberships/{user_id}/role` | `team_membership.read` of `oauth2` |
| `GetPlatformUser` | `GET /platform/users/{user_id}` | `user.read` of `oauth2` |
| `GetPlatformUserPasswordState` | `GET /platform/users/{user_id}/password` | `user.read` of `oauth2` |
| `ListMyPlatformConsents` | `GET /platform/users/me/consents` | `user.read` of `oauth2` |
| `ListMyPlatformIdentityLinks` | `GET /platform/users/me/identity_links` | `user.read` of `oauth2` |
| `ListMyPlatformPasskeys` | `GET /platform/users/me/passkeys` | `user.read` of `oauth2` |
| `ListMyPlatformSessions` | `GET /platform/users/me/sessions` | `session.read` of `oauth2` |
| `ListMyPlatformTeams` | `GET /platform/users/me/teams` | `team.read` of `oauth2` |
| `ListPlatformUserIdentityLinks` | `GET /platform/users/{user_id}/identity_links` | `user.read` of `oauth2` |
| `ListPlatformUserPasskeys` | `GET /platform/users/{user_id}/passkeys` | `user.read` of `oauth2` |
| `ListPlatformUserTeams` | `GET /platform/users/{user_id}/teams` | `user.read`, `team_membership.read` of `oauth2` |
| `QueryPlatformSessions` | `POST /platform/sessions/query` | `session.read` of `oauth2` |
| `QueryPlatformTeams` | `POST /platform/teams/query` | `team.read` of `oauth2` |
| `QueryPlatformUsers` | `POST /platform/users/query` | `user.read` of `oauth2` |
| `RevokeMyPlatformConsent` | `DELETE /platform/users/me/consents/{consent_id}` | none |
| `RevokeMyPlatformConsents` | `DELETE /platform/users/me/consents` | none |
| `RevokeMyPlatformSession` | `DELETE /platform/sessions/me` | none |
| `RevokePlatformSession` | `DELETE /platform/sessions/{session_id}` | `session.delete` of `oauth2` |
| `RevokePlatformUserConsents` | `DELETE /platform/users/{user_id}/consents` | `user.write` of `oauth2` |
| `SetPlatformTeamRole` | `PUT /platform/teams/{team_id}/memberships/{user_id}/role` | `team_membership.write` of `oauth2` |
| `SetPlatformUserPassword` | `PUT /platform/users/{user_id}/password` | `user.set_password` of `oauth2` |
| `UpdateMyPlatformPasskey` | `PATCH /platform/users/me/passkeys/{passkey_id}` | none |
| `UpdateMyPlatformUser` | `PATCH /platform/users/me` | `user.write` of `oauth2` |
| `UpdatePlatformTeam` | `PATCH /platform/teams/{team_id}` | `team.write` of `oauth2` |
| `UpdatePlatformUser` | `PATCH /platform/users/{user_id}` | `user.write` of `oauth2` |
| `EvaluatePolicy` | `POST /projects/{project_id}/policies/evaluate` | `policy.read` of `oauth2` |
| `GetPolicy` | `GET /projects/{project_id}/policies/{policy_id}` | `policy.read` of `oauth2` |
| `GetPolicyRevision` | `GET /projects/{project_id}/policies/revisions/{revision_id}` | `policy.read` of `oauth2` |
| `ListPolicies` | `GET /projects/{project_id}/policies` | `policy.read` of `oauth2` |
| `ListPolicyRevisions` | `GET /projects/{project_id}/policies/{policy_id}/revisions` | `policy.read` of `oauth2` |
| `PublishPolicy` | `POST /projects/{project_id}/policies` | `policy.write` of `oauth2` |
| `ListProjectPreviews` | `GET /projects/{project_id}/previews` | `deployment.read` of `oauth2` |
| `RemoveProjectPreview` | `POST /projects/{project_id}/previews/remove` | `deployment.write` of `oauth2` |
| `AddProjectOrigin` | `POST /projects/{project_id}/origins` | `origin.write` of `oauth2` |
| `CompleteProjectClaim` | `POST /projects/{project_id}/claim/complete` | none |
| `CreateProject` | `POST /projects` | `project.write` of `oauth2` |
| `CreateProjectClaim` | `POST /projects/{project_id}/claim/init` | `project.write` of `oauth2` |
| `GetProject` | `GET /projects/{project_id}` | `project.write` of `oauth2` |
| `GetProjectClaimStatus` | `GET /projects/{project_id}/claim/status` | `project.write` of `oauth2` |
| `GetProjectClaimWindow` | `GET /projects/{project_id}/claim/window` | none |
| `ListMyProjects` | `GET /platform/users/me/projects` | `project.read` of `oauth2` |
| `ListProjectMembers` | `GET /projects/{project_id}/members` | `project.write` of `oauth2` |
| `QueryProjects` | `POST /projects/query` | `project.write` of `oauth2` |
| `RemoveProjectOrigin` | `POST /projects/{project_id}/origins/remove` | `origin.delete` of `oauth2` |
| `UpdateProject` | `PATCH /projects/{project_id}` | `project.write` of `oauth2` |
| `BuildRelease` | `POST /projects/{project_id}/releases/build` | `release.write` of `oauth2` |
| `CreateRelease` | `POST /projects/{project_id}/releases` | `release.write` of `oauth2` |
| `GetRelease` | `GET /projects/{project_id}/releases/{release_id}` | `release.read` of `oauth2` |
| `ListReleases` | `GET /projects/{project_id}/releases` | `release.read` of `oauth2` |
| `RevokeRelease` | `POST /projects/{project_id}/releases/{release_id}/revoke` | `release.write` of `oauth2` |
| `CreateRoleAssignment` | `POST /projects/{project_id}/role_assignments` | `role_assignment.create` of `oauth2` |
| `DeleteRoleAssignment` | `DELETE /projects/{project_id}/role_assignments/{role_assignment_id}` | `role_assignment.delete` of `oauth2` |
| `GetRoleAssignment` | `GET /projects/{project_id}/role_assignments/{role_assignment_id}` | `role_assignment.read` of `oauth2` |
| `QueryRoleAssignments` | `POST /projects/{project_id}/role_assignments/query` | `role_assignment.read` of `oauth2` |
| `GetSchema` | `GET /projects/{project_id}/schemas/{schema_id}` | `schema.read` of `oauth2` |
| `ListSchemas` | `GET /projects/{project_id}/schemas` | `schema.read` of `oauth2` |
| `PublishSchema` | `POST /projects/{project_id}/schemas` | `schema.write` of `oauth2` |
| `Search` | `POST /platform/search` | `project.write` of `oauth2` |
| `CreateSession` | `POST /projects/{project_id}/sessions` | `session.write` of `oauth2` |
| `ExchangeHandoff` | `POST /projects/{project_id}/sessions/exchange` | `session.write` of `oauth2` |
| `GetMySession` | `GET /projects/{project_id}/sessions/me` | none |
| `GetMySessionCsrfToken` | `GET /projects/{project_id}/sessions/me/csrf` | none |
| `GetSession` | `GET /projects/{project_id}/sessions/{session_id}` | `session.read` of `oauth2` |
| `QuerySessions` | `POST /projects/{project_id}/sessions/query` | `session.read` of `oauth2` |
| `RevokeMySession` | `DELETE /projects/{project_id}/sessions/me` | none |
| `RevokeSession` | `DELETE /projects/{project_id}/sessions/{session_id}` | `session.delete` of `oauth2` |
| `CreateSignIn` | `POST /projects/{project_id}/sign_ins` | `auth_attempt.write` of `oauth2` |
| `CreateSignUp` | `POST /projects/{project_id}/sign_ups` | `auth_attempt.write` of `oauth2` |
| `VerifySignIn` | `POST /projects/{project_id}/sign_ins/{attempt_id}/verify` | `auth_attempt.write` of `oauth2` |
| `GetLive` | `GET /livez` | none |
| `GetReady` | `GET /readyz` | none |
| `CreateTeam` | `POST /projects/{project_id}/teams` | `team.write` of `oauth2` |
| `CreateTeamMembership` | `POST /projects/{project_id}/teams/{team_id}/memberships` | `team_membership.create` of `oauth2` |
| `DeactivateTeam` | `DELETE /projects/{project_id}/teams/{team_id}` | `team.delete` of `oauth2` |
| `DeleteTeamMembership` | `DELETE /projects/{project_id}/teams/{team_id}/memberships/{user_id}` | `team_membership.delete` of `oauth2` |
| `GetTeam` | `GET /projects/{project_id}/teams/{team_id}` | `team.read` of `oauth2` |
| `QueryTeams` | `POST /projects/{project_id}/teams/query` | `team.read` of `oauth2` |
| `UpdateTeam` | `PATCH /projects/{project_id}/teams/{team_id}` | `team.write` of `oauth2` |
| `CompleteMyPasskeyRegistration` | `POST /projects/{project_id}/users/me/passkeys/registrations/{registration_id}` | none |
| `CompleteUserPasskeyRegistration` | `POST /projects/{project_id}/users/{user_id}/passkeys/registrations/{registration_id}` | `user.write` of `oauth2` |
| `CreateMyPasskeyRegistration` | `POST /projects/{project_id}/users/me/passkeys/registrations` | none |
| `CreateMyPersonalAccessToken` | `POST /platform/users/me/personal_access_tokens` | `personal_access_token.create` of `oauth2` |
| `CreateUser` | `POST /projects/{project_id}/users` | `user.write` of `oauth2` |
| `CreateUserPasskeyRegistration` | `POST /projects/{project_id}/users/{user_id}/passkeys/registrations` | `user.write` of `oauth2` |
| `DeleteMyIdentityLink` | `DELETE /projects/{project_id}/users/me/identity_links/{identity_link_id}` | none |
| `DeleteMyPasskey` | `DELETE /projects/{project_id}/users/me/passkeys/{passkey_id}` | none |
| `DeleteUser` | `DELETE /projects/{project_id}/users/{user_id}` | `user.delete` of `oauth2` |
| `DeleteUserPasskey` | `DELETE /projects/{project_id}/users/{user_id}/passkeys/{passkey_id}` | `user.write` of `oauth2` |
| `GetMyPasswordState` | `GET /projects/{project_id}/users/me/password` | `user.read` of `oauth2` |
| `GetMyUser` | `GET /projects/{project_id}/users/me` | `user.read` of `oauth2` |
| `GetMyUserSchema` | `GET /projects/{project_id}/users/me/schema` | `schema.read` of `oauth2` |
| `GetUser` | `GET /projects/{project_id}/users/{user_id}` | `user.read` of `oauth2` |
| `GetUserPasswordState` | `GET /projects/{project_id}/users/{user_id}/password` | `user.read` of `oauth2` |
| `ListMyConsents` | `GET /projects/{project_id}/users/me/consents` | `user.read` of `oauth2` |
| `ListMyIdentityLinks` | `GET /projects/{project_id}/users/me/identity_links` | `user.read` of `oauth2` |
| `ListMyPasskeys` | `GET /projects/{project_id}/users/me/passkeys` | `user.read` of `oauth2` |
| `ListMyPersonalAccessTokens` | `GET /platform/users/me/personal_access_tokens` | `personal_access_token.read` of `oauth2` |
| `ListMySessions` | `GET /projects/{project_id}/users/me/sessions` | `session.read` of `oauth2` |
| `ListMyTeams` | `GET /projects/{project_id}/users/me/teams` | `team.read` of `oauth2` |
| `ListUserIdentityLinks` | `GET /projects/{project_id}/users/{user_id}/identity_links` | `user.read` of `oauth2` |
| `ListUserPasskeys` | `GET /projects/{project_id}/users/{user_id}/passkeys` | `user.read` of `oauth2` |
| `ListUserTeams` | `GET /projects/{project_id}/users/{user_id}/teams` | `user.read`, `team_membership.read` of `oauth2` |
| `QueryUsers` | `POST /projects/{project_id}/users/query` | `user.read` of `oauth2` |
| `RevokeMyConsent` | `DELETE /projects/{project_id}/users/me/consents/{consent_id}` | none |
| `RevokeMyConsents` | `DELETE /projects/{project_id}/users/me/consents` | none |
| `RevokeMyPersonalAccessToken` | `DELETE /platform/users/me/personal_access_tokens/{personal_access_token_id}` | `personal_access_token.delete` of `oauth2` |
| `RevokeUserConsents` | `DELETE /projects/{project_id}/users/{user_id}/consents` | `user.write` of `oauth2` |
| `SetUserPassword` | `PUT /projects/{project_id}/users/{user_id}/password` | `user.set_password` of `oauth2` |
| `UpdateMyPasskey` | `PATCH /projects/{project_id}/users/me/passkeys/{passkey_id}` | none |
| `UpdateMyUser` | `PATCH /projects/{project_id}/users/me` | `user.write` of `oauth2` |
| `UpdateUser` | `PATCH /projects/{project_id}/users/{user_id}` | `user.write` of `oauth2` |
| `DeleteVariable` | `DELETE /projects/{project_id}/variables/{variable_name}` | `variable.write` of `oauth2` |
| `GetVariable` | `GET /projects/{project_id}/variables/{variable_name}` | `variable.read` of `oauth2` |
| `ListVariables` | `GET /projects/{project_id}/variables` | `variable.read` of `oauth2` |
| `SetVariables` | `PATCH /projects/{project_id}/variables` | `variable.write` of `oauth2` |

### Security schemes

- `sessionCookie`: The session cookie issued at session creation or superseding handoff exchange. A browser holds it as `__Host-zitadel_session`, with `Secure`. Over plain http to a loopback host (`localhost`, `127.0.0.1`, `::1`) the server sets it as `zitadel_session` instead, without `Secure` or the prefix, so that Safari keeps it, and accepts that name there too; `__Host-zitadel_session` takes precedence. A program sends `__Host-zitadel_session` over any transport. A missing or invalid cookie yields `401` with code `auth.unauthorized` and the message `Missing or invalid session token.` Cross-site request forgery (CSRF) protection: a state-changing request that this cookie authenticates must come from the same origin. A cross-site browser request is refused with `403` and code `auth.csrf_invalid`. Every such request must also send the session's token from `GET /sessions/me/csrf` in the `X-Zitadel-CSRF` header, or it answers the same `403`. The only exceptions are the `POST …/query` reads and `POST /invitations/lookup`, which need no token. Safe methods (`GET`) are not checked. A request a project secret authenticates is not affected.

### Credentials

`NewClientWithToken(host, accessToken, transportOptions)` builds a client with a Bearer token. Each credential is resolved once, when the client is built: the argument you pass wins, then the environment variable (`ZITADEL_NEXT_GEN_BASE_URL` for the host, `ZITADEL_NEXT_GEN_TOKEN` for the token); an empty value counts as unset. A host or token that cannot be resolved returns `ErrMissingCredential` there and then, not on the first request. `NewClientWithTokenProvider(host, provider, transportOptions)` takes a function returning the current token instead of a static one; the function runs for every request and receives the context of the call.

Each security scheme has an authenticator of its own in `pkg/auth` (`pkg/auth/oauth` for OAuth2 and OpenID Connect), and its constructor resolves credentials the same way. A credential you pass wins. An empty string is read once, when the authenticator is built, from the variable of that scheme, and an empty variable counts as unset. A credential found in neither place returns an error that matches `auth.ErrMissingCredential` (and, for a Bearer scheme, `auth.ErrInvalidBearerToken`) and names the variable, so the client fails when it is built and not on the first request. A Bearer scheme also has a `New<Scheme>AuthenticatorWithProvider(host, provider)` constructor, which asks the provider for the token on every request and reads no variable.

| Variable | Security scheme | Credential |
|---|---|---|
| `ZITADEL_NEXT_GEN_CLIENT_ID` | `oauth2` | `clientId` |
| `ZITADEL_NEXT_GEN_CLIENT_SECRET` | `oauth2` | `clientSecret` |
| `ZITADEL_NEXT_GEN_REDIRECT_URI` | `oauth2` | `redirectUri` |
| `ZITADEL_NEXT_GEN_API_KEY` | `sessionCookie` | `apiKey` |

```go file
import (
	"context"
	"os"

	"zitadelclient/pkg"
)

func newClient() (*zitadelclient.Client, error) {
	return zitadelclient.NewClientWithTokenProvider("https://api.example.com", func(ctx context.Context) (string, error) {
		return os.Getenv("API_TOKEN"), nil
	}, nil)
}
```

### Credentials per security scheme

`NewClientWithCredentials(host, zitadelclient.Credentials{...}, transportOptions)` takes one optional `Authenticator` for each security scheme of the API, in a field named after the scheme. Each operation uses the credential of the first scheme in its own security requirement that you configured, and there is no per-call override. The single authenticator, when there is one, serves an operation none of your scheme credentials matches. An operation that declares no security never sends a credential.

### Cookie parameters

A cookie parameter is sent exactly as you give it when every character is a legal RFC 6265 cookie-octet: printable ASCII except space, double quote, comma, semicolon and backslash. A value with any other character fails with `ErrInvalidCookie` before any request is sent, so percent-encode such a value first. The SDK never encodes a cookie value for you.

### Errors

An API error (`ApiException` and every subclass) carries `StatusCode()`, `ResponseHeaders()`, `ResponseBody()`, `ErrorBody()`, and the request it answers: `RequestMethod()` and `RequestPath()` (the path without its query string). `Error()` shows them on a `Request: METHOD /path` line after the status code. `NetworkException` and `NetworkTimeoutException` carry them too.

When a body fails to decode inside a nested value, the error text ends with the path of the property, such as `items[2].price`.

### Operations with several success responses

When an operation declares several 2xx responses with different schemas, it returns a union, and the body is decoded as the schema of the status code the server answered with, never by guessing from its shape. `IsVariant()` tells which schema it holds and `AsVariant()` reads it.

### Models

A model is a plain struct, and every property has a `With<Property>` method with a value receiver that returns a changed copy, so the original is never touched; an optional or nullable property also has `Without<Property>`. The copy is shallow: a slice or a map in the copy is the same one the original holds, so clone it before you change it in place.

### Closing the client

`client.Close()` closes the client, and closing it twice does nothing more. The client is marked closed at once, so a call that starts afterwards fails with `ErrClientClosed`. A call already in flight finishes, retries included, and the connections the SDK created are released when the last one ends. Streams that are still open are cancelled. The SDK never closes an `http.RoundTripper` you supplied.

### Response compression

Requests advertise `Accept-Encoding: gzip, deflate, br, zstd` unless you set your own, and the SDK decodes `gzip`, `deflate`, `br` and `zstd` responses before it reads them, dropping `Content-Encoding` and `Content-Length` from the headers it returns. A response in another encoding is returned as it arrived.

To decode an encoding the SDK has no codec for, register a decoder on the transport options: `NewTransportOptionsBuilder().ContentDecoder("zstd", func(encoded []byte) ([]byte, error) { return zstd.Decompress(nil, encoded) })`. A decoder is a function from the encoded body bytes to the decoded bytes. On a buffered call the name is advertised in `Accept-Encoding` after the built-in codecs and a body sent with that encoding is decoded through your decoder, which replaces a built-in codec of the same name. A streamed call advertises only the built-in codecs. No codec library is bundled.

### Logging

The SDK logs nothing unless you add the logging hook: `zitadelclient.WithCallHook(zitadelclient.NewLoggingCallHook(nil))`. It writes to `slog.Default()`, or to a `*slog.Logger` of your own with `NewLoggingCallHook(logger)`.

A call then writes one debug record when it ends, with the fields `operation.name`, `http.request.method`, `server.address`, `url.template`, `http.response.status_code`, `http.client.request.duration` (seconds), `http.request.attempts` (one more than the retries; the replay after a `401` is not counted), `http.request.body.size` (bytes before compression; none for a streamed or multipart body), `http.response.body.size` (the `Content-Length`), `http.response.content_type`, `error.type`, `http.response.request_id` (the `x-request-id` the server sent) and `trace_id`; a field with no value is left out. Each retry writes one warn record before its wait, with the first four of those fields, the status, `trace_id`, `retry.reason` (`timeout`, `rate_limit`, `status` or `network_error`), `retry.attempt` and `retry.delay` (seconds). At level -8, below debug, it also writes the names of the headers, never their values. The only header values in a record are the media type, the `Content-Length` and the `x-request-id` of the response. No record holds any other header value, a query string, a body, the URL that was sent or a credential, and a failure is not logged as an error, because you receive it.

A hook of your own reads the size of the request body from `outcome.RequestBodySize`. The fields that a span also has are named like the attributes of the OpenTelemetry hook. Put the logging hook after that one in `ChainCallHooks`, and `trace_id` is the trace of the call. The SDK does not use the OpenTelemetry logs API: connect `log/slog` to OpenTelemetry in your application.

The current trace context is sent as `traceparent` and `tracestate` request headers once you register a propagator with `SetTraceContextPropagator`.

### Configuration and transport options

`Configuration` holds what belongs to the API (the base URL and the default headers) and `TransportOptions` holds how bytes travel (proxy, TLS, timeout, retries and redirects). They stay two objects on purpose: one transport can serve several APIs, and one API can be reached through different transports.

### Default query parameters

The client option `WithDefaultQueryParams(map)` (or `NewConfigurationBuilder().DefaultQueryParams(map)`) sets query parameters once for every request, for example a tenant or an API version. A value is a string, a number, a boolean or a list of them, and a parameter the call sends itself under the same name wins. Like a default header it goes to every URL the client calls, and never to the OAuth2 token endpoint or the OpenID Connect discovery document.

### Versioning

The version of this package is `0.0.1`. It is the version the generator was given and is not derived from the API document, so raise it when you generate from a changed document. The package follows semantic versioning: the clients, the options, the models and the errors are its public API. The oldest supported runtime is under Requirements, and it moves up when that release reaches its end of life.

## Development

The package has a `Makefile` with a target for each step below.

### Build

```bash
go build ./...
```

### Test

```bash
go test ./...
```

### Format and lint

```bash
# Format (gofmt is built into the Go toolchain)
go fmt ./...
gofumpt -w .

# Static analysis
go vet ./...

# Lint (runs errcheck, govet, ineffassign, staticcheck and unused)
golangci-lint run
```

### Dependency audit

```bash
make audit
```

Fails when a dependency has a known vulnerability (`govulncheck`, only the vulnerable code the module actually calls).

### Package

- Module: `zitadelclient`
- Version: `0.0.1`
- License: MIT

## Platform notes

A `format: date` value is a `civil.Date` (`cloud.google.com/go/civil`), which has no time of day and no time zone.

## Caveats

### Decimal precision

`format: decimal` fields and parameters are typed as `decimal.Decimal`
from `github.com/shopspring/decimal`. The digits are read from the
JSON text without passing through a `float64`, so exact decimal values
survive deserialization unchanged, and they are written back with every
digit and trailing zero: a `type: number` decimal as a bare JSON number
in plain notation, a `type: string` decimal as a JSON string. You can
safely do arithmetic on prices, balances, and other money-typed fields
using `decimal.Decimal`'s exact operators.

A bare `type: number` with no format, `format: float` and
`format: double` are `float64` (or `float32`), which **cannot**
represent every decimal fraction exactly (`0.1 + 0.2` is
`0.30000000000000004`). Do not use a float-typed field for money.

`format: int64` is unaffected — Go's `int64` natively represents the
full 64-bit range without precision loss.

### Optional and nullable

A property that is optional and a property that is nullable are both a nil pointer, so a missing key and an explicit `null` read the same once decoded, and neither is written back. A property that is required and nullable must be present when decoding and is always written, as `null` when it has no value. A required nullable query parameter is kept the same way: when its value is `nil` the key is still sent, with an empty value (`?key=`). An optional nullable property that has a schema default is a `models.Nullable[T]` instead: absent writes the default, `null` writes `null` and a value writes the value.

### Unknown enum values and discriminators

An enum value the document does not list, and a discriminator value that maps to no schema, fail loudly with `SerializationException` when a response is decoded. They are never replaced by a default or kept as a raw value, so generate the SDK again when the API adds a value.

### Response headers

Every line of a header the server repeats is kept as its own value, in the order received, and nothing is joined. Names match without regard to case. `Get(name)` returns the first value and `Values(name)` returns every value, so a `Set-Cookie` whose `Expires` contains a comma comes back intact.

### Schema constraints

The constraints `pattern`, `minLength`, `maxLength`, `minimum`, `maximum`,
`multipleOf`, `minItems` and `maxItems` are validated by the server, and by
the generated models only where Go's model layer does it natively. Go's
`encoding/json` validates types, and the generated models additionally check
that required properties are present, that enum values are declared members
and that `format: uri` and `format: byte` values are well formed. The numeric,
string and array constraints above are not checked on the client; if you want
fast-fail validation before the network round trip, plug in a JSON Schema
validator library.

A `uniqueItems` array is held in a `models.Set[T]` and written in a defined
order, whatever order its members were added in: strings in code point order
and numbers in numeric order, so equal sets always give the same bytes. Do not
rely on the order of any other kind of member.

Constraint validation can be turned on with the `ValidateConstraints` configuration option, which is off by default. The SDK then checks every request body against the `minLength`, `maxLength`, `pattern`, `minimum`, `maximum`, `exclusiveMinimum`, `exclusiveMaximum`, `multipleOf`, `minItems`, `maxItems`, `minProperties` and `maxProperties` keywords of its schema and of the models it holds before the request is sent, and refuses a body that breaks one with an argument error such as `Invalid request body: label must be at least 2 characters long`. Responses are never checked, and a pattern the regular expression engine cannot compile is not enforced.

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

`mutualTLS` security schemes produce no authenticator. Configure the client certificate on your own `http.RoundTripper` and pass it as described under Custom HTTP client.

### Conditional-required validation (`dependentRequired` / `dependentSchemas`)

JSON Schema 2019-09 keywords for "if field X is present, field Y is
also required" are **not enforced** by this SDK. No mainstream
OpenAPI client codegen implements them. The server is the authoritative
validator; if you want client-side checking, plug in a JSON Schema
validator library for your language.

### SOCKS proxies

`TransportOptionsBuilder.Proxy(...)` accepts only `http://` and `https://` URLs.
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
