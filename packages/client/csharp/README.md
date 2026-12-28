# Zitadel NextGen SDK

Auto-generated C# SDK client for the Zitadel NextGen API.

## API information

- **License:** MIT (https://spdx.org/licenses/MIT.html)

## Requirements

- **.NET 10** (Long Term Support, supported until November 2028) runtime / SDK or newer
- **C# 14** language version (`LangVersion=14`)
- **dotnet CLI 10.x** or newer — install from <https://dotnet.microsoft.com/download/dotnet/10.0>

Tooling baked into the project:

- **Formatter:** `dotnet format` (built into the SDK) and `dotnet csharpier`
- **Linter / style:** `dotnet csharpier check` and `dotnet format --verify-no-changes`, with `EnforceCodeStyleInBuild=true` applying the `.editorconfig` code-style rules during the build
- **Static analysis:** [`Microsoft.CodeAnalysis.NetAnalyzers`](https://learn.microsoft.com/dotnet/fundamentals/code-analysis/overview) (Roslyn analyzers), with `EnableNETAnalyzers=true` and `AnalysisLevel=latest-all`

## Installation

```bash
dotnet add package ZitadelClient
```

## Usage

```csharp statements
using ZitadelClient;

var host =
    Environment.GetEnvironmentVariable("ZITADEL_NEXT_GEN_BASE_URL")
    ?? throw new InvalidOperationException("ZITADEL_NEXT_GEN_BASE_URL is not set");
var token =
    Environment.GetEnvironmentVariable("ZITADEL_NEXT_GEN_TOKEN")
    ?? throw new InvalidOperationException("ZITADEL_NEXT_GEN_TOKEN is not set");
using var client = Client.WithToken(host, token);
await client.System.GetLiveAsync();
```

Errors derive from
`OpenAPIException`; `ApiException` carries an HTTP response or a transport
failure, `NetworkException` and `NetworkTimeoutException` mean no HTTP response
arrived, and `TooManyRequestsException` is HTTP 429. See [SKILLS.md](SKILLS.md)
for authentication, servers and error handling.

### Raw responses

Every operation has a `...WithHttpInfoAsync` variant returning an `ApiResult<T>`
with `StatusCode`, `Data`, `RawBody` and the lower-cased `Headers`. It is the way
to read a response header. An operation whose success response declares headers
also has a `<Operation>ResponseHeaders` type;
`<Operation>ResponseHeaders.From(result.Headers)` reads them in their declared types. A 4xx, 5xx or default response that declares headers has its own `<Operation><Status>ResponseHeaders` type, where the status is the code (404), Client for 4XX, Server for 5XX or Default, read the same way from the error's response headers.

### Timeouts

`TransportOptions.Builder().Timeout(5000)` sets one end-to-end budget in milliseconds for the whole call: the connection, every redirect, every retry and the response body. A call that exceeds it fails with `NetworkTimeoutException`. The default is 60000 ms, and `null` waits indefinitely.

`TransportOptions.Builder().MaxResponseBytes(n)` bounds a buffered response body to `n` bytes (off by default): a body that passes it, on the wire or once decompressed, fails with `ResponseTooLargeException` and is never retried. A streamed response is not bounded by it.

### Automatic retries

A failed request is retried automatically, twice by default:
`TransportOptionsBuilder.MaxRetries(n)` sets the number of retries and `0`
turns them off. A retry is made after a network error that happened before a
response arrived and after the statuses 408, 409, 429 and 500-599 (not 501).
The wait is 0.5 s doubling to 8 s with up to 25% jitter, or the `Retry-After`
the server sent (seconds or an HTTP date, at most 60 s). A `Retry-After-Ms` header (milliseconds, at most 60 seconds) is read before it, and an `X-Should-Retry` header of `true` or `false` overrides the status list for a status of 400 or more. Retries never extend
the request timeout, cancelling stops them, every retry rebuilds the headers
(so it carries current authentication), and a single-use `BodySource`, or a
multipart body with a single-use file part, is never retried.

`ShouldRetry` in the per-call options decides for one call. It is given the failed attempt (a `RetryInfo`) and whether the SDK would send it again, and its answer replaces that decision: `false` stops, `true` retries a status or a dropped connection the SDK would not retry. It is asked only while a retry is still possible, so `MaxRetries`, the timeout and a single-use body keep their limits, and it is not asked after a timeout or for a 401, which the credential renewal answers. An error it throws ends the call. An operation whose document turns retries off (`x-fern-retries` with `disabled: true`) is sent once, whatever the options say.

`TransportOptionsBuilder.TimeProvider(timeProvider)` injects the clock the SDK reads time from and waits on: a `System.TimeProvider` (by default `TimeProvider.System`) that supplies the time for token expiry, `Retry-After` dates, call deadlines and the call duration a hook reads, and the waits for retries. A test passes a time provider whose clock and timers it controls. `TransportOptionsBuilder.Jitter(false)` turns off the random jitter on retry waits, which is on by default, so each wait is exactly the computed delay.

### Idempotency key

Name an idempotency header in the transport options and the SDK adds one generated key to every call whose method is not GET, HEAD, OPTIONS or TRACE. The key is made once per call and every retry sends the same value. A key you send yourself, in the default or the per-call headers, is kept and repeated the same way.

```csharp statements
using ZitadelClient;

TransportOptions transport = TransportOptions.Builder()
    .IdempotencyHeader("Idempotency-Key")
    .Build();
```

### Expired tokens

When an OAuth2 or OpenID Connect call is answered with 401, the cached access token is dropped (the refresh token is kept) and the request is sent once more with fresh headers. A second 401 is reported as `UnauthorizedException`. A single-use body, or a multipart body with a single-use file part, is not sent again. API key, basic and bearer authenticators never send a request again unless a challenge callback gives new credentials, and a call that carries its own `Authorization` header is never sent again.

### Saving and revoking a token

An OAuth2 or OpenID Connect authenticator keeps its token in memory. To use it again in a later process, save the token that `SetTokenListener` hands you after every grant and refresh, and give it to `RestoreToken` before the first call. `SetTokenParams` adds parameters such as `audience` to every token request. `RevokeTokenAsync` ends the token at the revocation URL of the server (RFC 7009) and forgets it, for a sign-out. The URL is the argument of the call, or else the one set with `SetRevocationUrl`, which starts as the `x-revocation-url` of the security scheme; with neither, the call fails and nothing is sent. A refused revocation keeps the token, so the call can be repeated.

### Step-up authentication

An API can refuse a call and say what would make it succeed: `insufficient_user_authentication` asks the user to sign in again, with a stronger method or more recently (RFC 9470), and `insufficient_scope` asks for a token with more scopes (RFC 6750). Set a challenge callback on the authenticator to answer it. The callback is given the challenge of the `WWW-Authenticate` header, the description of the call and a client for the authorization server. When it returns an authenticator, the SDK sends the call once more with those credentials and keeps them for later calls. When it returns nothing, the caller gets the error of the API.

```csharp file
using ZitadelClient;
using ZitadelClient.Auth;

internal static class StepUp
{
    /// <summary>Your own sign-in: it sends the user to the authorization server and returns the new access token.</summary>
    public delegate Task<string> SignIn(string? acrValues, int? maxAge, string? scope, CancellationToken cancellationToken);

    public static Client CreateClient(string host, string token, SignIn signIn)
    {
        var authenticator = new BearerAuthenticator(host, token);
        authenticator.SetChallengeCallback(async (challenge, call, authServer, cancellationToken) =>
        {
            string? error = challenge.Error;
            // Any other challenge keeps its error.
            if (error is not "insufficient_user_authentication" and not "insufficient_scope")
            {
                return null;
            }
            string newToken = await signIn(challenge.AcrValues, challenge.MaxAge, challenge.Scope, cancellationToken);
            return new BearerAuthenticator(host, newToken);
        });
        return Client.WithAuthenticator(authenticator);
    }
}
```

Calls that meet the same challenge at the same time wait for one run of the callback and share its answer, and the time it takes does not count against the timeout of the call. An error it raises reaches the caller. A call is sent again once at most, and never when its body can be sent only once or when it carries its own `Authorization` header. When the API later refuses the new credentials with 401 and the callback returns nothing, the authenticator goes back to its own. The callback must not use the client it answers for.

### Client-initiated backchannel authentication (CIBA)

With CIBA the user approves a sign-in on another device, such as a phone, while the call waits. The SDK has no authenticator for it, because an OpenAPI document cannot describe it, but a challenge callback is enough to build one. The callback below asks the authorization server to contact the user, then polls the token endpoint at the pace the server sets and returns the new token. Set it on the authenticator as in the section above. The client it is given posts forms over the transport of the SDK, with its proxy, TLS and timeout settings, sends each form once and raises the OAuth 2 server error for a refusal. The recipe waits through the call, so a test can replace the wait.

```csharp file
using ZitadelClient.Auth;
using ZitadelClient.Errors;

internal static class BackchannelSignIn
{
    public static ChallengeCallback Callback(
        string host, Uri backchannelUrl, Uri tokenUrl, string clientId, string clientSecret, string loginHint)
    {
        return async (challenge, call, authServer, cancellationToken) =>
        {
            // Any other challenge keeps its error.
            if (challenge.Error != "insufficient_user_authentication")
            {
                return null;
            }

            // Ask the authorization server to contact the user.
            var request = new Dictionary<string, string>
            {
                ["client_id"] = clientId,
                ["client_secret"] = clientSecret,
                ["login_hint"] = loginHint,
                ["scope"] = "openid",
                ["binding_message"] = $"Approve {call.OperationId}",
            };
            if (challenge.AcrValues is not null)
            {
                request["acr_values"] = challenge.AcrValues;
            }
            var started = await authServer.PostFormAsync(backchannelUrl, request, cancellationToken);

            // Poll the token endpoint until the user has answered.
            var poll = new Dictionary<string, string>
            {
                ["grant_type"] = "urn:openid:params:grant-type:ciba",
                ["auth_req_id"] = $"{started["auth_req_id"]}",
                ["client_id"] = clientId,
                ["client_secret"] = clientSecret,
            };
            long interval = started.GetValueOrDefault("interval") is long seconds ? seconds : 5;
            while (true)
            {
                await Task.Delay(TimeSpan.FromSeconds(interval), call.Clock, cancellationToken);
                try
                {
                    var token = await authServer.PostFormAsync(tokenUrl, poll, cancellationToken);
                    return new BearerAuthenticator(host, $"{token["access_token"]}");
                }
                catch (OAuth2ServerException refusal)
                {
                    string? code = refusal.Code;
                    if (code == "slow_down")
                    {
                        // The server asks for five more seconds between two polls.
                        interval += 5;
                    }
                    else if (code == "expired_token")
                    {
                        // The user did not answer in time, so the caller gets the error of the API.
                        return null;
                    }
                    else if (code != "authorization_pending")
                    {
                        // Any other refusal, such as access_denied, reaches the caller.
                        throw;
                    }
                }
            }
        };
    }
}
```

### Request id

The SDK sends no request id by default. `TransportOptions.Builder().InjectRequestId(true)` adds a unique `X-Request-ID` header to every request unless you set your own (header names are matched case-insensitively). Quote it when you report a problem with a call.

### Cancellation

Every operation takes a trailing `CancellationToken cancellationToken = default`.
Cancelling it aborts the in-flight request and raises
`OperationCanceledException`, which is distinct from the
`NetworkTimeoutException` raised when the request timeout elapses.
`TransportOptionsBuilder.CancellationToken(...)` sets a client-level token that
is linked with every call's token, so either one cancels the request. It covers
a streamed body for its whole life: cancelling it while the body is open aborts
the connection, and the next read raises the same error. Pass the built options
as the second constructor argument: `new Client(authenticator, transport)`.

```csharp file
using ZitadelClient;

public static class Cancellation
{
    public static async Task GetLiveWithinTwoSecondsAsync(Client client)
    {
        using var cts = new CancellationTokenSource(TimeSpan.FromSeconds(2));
        await client.System.GetLiveAsync(cancellationToken: cts.Token);
    }
}
```

### Streaming

An operation whose success response is binary (an octet stream, an image, `type: string, format: binary`) returns a `ByteStream` instead of the whole body in memory, so a large download never has to fit in memory. The call returns as soon as the response headers arrive, and the body is read as you consume it. A `ByteStream` has the status code, the lower-cased headers and an idempotent `Dispose()` that aborts the connection instead of draining it, so close it when you stop early (`await using`). `ReadAllAsync()` reads the rest into memory and leaves the stream closed.

The call `timeout` covers the wait for the response headers and stops there. `IdleTimeout` (in `TransportOptions`, default 60 seconds, `0` or `null` disables it) bounds the gap between two reads of the body and raises `NetworkTimeoutException`. Retries, redirects, token refresh and the error contract apply up to the headers exactly as for a buffered call; a request is never retried after the first body byte, and a non-2xx status raises the usual typed error with its body read up to 64 KiB and never returns a stream. A connection reset, or a body that ends before its declared `Content-Length`, raises `StreamException`, a `NetworkException` with status 0. `client.Dispose()` cancels the streams that are still open, and their next read raises the closed-client error. A custom transport that does not implement `SendStreamingAsync` fails a stream call with `NotSupportedException` naming it, and its buffered calls keep working.

An operation whose request body is raw binary (`type: string, format: binary`) takes a `BodySource` instead of buffering the bytes, so a large upload never has to fit in memory. A `BodySource` is replayable, made with `BodySource.Of(bytes)`, `BodySource.OfFile(path)` or `BodySource.FromFactory(factory)` (a factory that opens a fresh stream each time), or single use, made with `BodySource.Once(stream)`. The body is sent as it is read: a known length (bytes, a file, or a length you pass) goes out as `Content-Length` and an unknown length is sent chunked. A replayable body is read again for a retry after a 5xx, a 429 or a network error and for a 307 or 308 redirect. A single-use body is never retried, so the original error is raised unchanged, and a 307 or 308 is refused with `Refusing to replay a streamed request body`; it is never buffered to make a replay possible. The SDK never closes a stream you pass to `Once` and closes the streams it opens itself from a file or a factory. It is replayed for a retry, a 307 or 308 redirect or a 401 token refresh only when every file part is replayable; a single-use part is never retried, and a redirect that needs the body again raises `Refusing to replay a streamed request body`. A 401 that refreshes the token follows the same rule, and an event stream request with a single-use body is never reconnected. A multipart file part is a `BodySource` too, and it is streamed: the parts are sent in order and each file part is read from its source as the body is sent, never held whole in memory, with `Content-Length` when every part's length is known and chunked otherwise. A multipart body is sent again for a retry, a redirect or a token refresh only when every file part is replayable.

An operation whose success response is JSON Lines (`application/x-ndjson`, `application/jsonl`, `application/jsonlines`), a JSON text sequence (`application/json-seq`, or a `+json-seq` type such as `application/geo+json-seq`) or server-sent events (`text/event-stream`) has no buffered method. It has a `<Operation>StreamAsync` method that takes the operation's parameters, its options object and a trailing `StreamOptions`, and returns a `JsonLinesStream<T>` of the schema type or an `SseStream<T>` of `ServerSentEvent<T>` (`Id`, `Event`, `Data`, `Retry` and the raw data text as `Raw`; `T` is the schema of the `data`, or a string). Iterate it (`await foreach`), and close it when you stop early. A JSON Lines line or JSON sequence record that does not decode or is `null`, and a line or event longer than `MaxEventBytes` (1 MiB), raise `SerializationException` and end the stream. A JSON sequence record starts with the RS byte (0x1E) and may span lines; a body with no RS byte is an error naming record 1.

An event stream reconnects when the connection ends, fails or stays silent for the idle timeout: it asks again with fresh headers and `Last-Event-ID`, waits the server's `retry` value or `ReconnectDelay` (1 second, doubling to 30 seconds with jitter), and raises the last failure after `MaxReconnects` failures in a row without an event (5; 0 for a request with a body; `-1` is unlimited). It never reconnects after a 204, a status other than 408, 429 and 5xx, a response that is not `text/event-stream`, a cancellation or `client.Dispose()`. An event named `error` raises `ApiException` with the response status and the data as its body, and a comment line such as a heartbeat counts as activity for the idle timeout. The generator option `sseTerminator` names a data value (such as `[DONE]`) that ends the stream and is not delivered. `StreamOptions` also takes `IdleTimeout` and `LastEventId`.

### Pagination

An operation that returns a list one page at a time has a `<Operation>PagesAsync` method next to its plain method. It takes the same parameters in the same order and returns a `Paginator<T, TCursor>`, where `T` is the item type and `TCursor` is the type of the cursor parameter. The method sends no request: the first request goes out when you first read an item or a page, and each next request goes out only when you ask for more, so stopping early sends nothing further and leaves nothing to close. Iterate the paginator (`await foreach`) for the items, or call `Pages()` for `Page<T, TCursor>` values with `Items`, `NextCursor` and `Result`, the same result that the `WithHttpInfoAsync` variant returns (an `IApiResult`, which you cast to the `ApiResult<T>` of the page type for the decoded body), so the status and headers stay reachable. Iterating again starts again from the starting position.

```csharp file
using ZitadelClient;
using ZitadelClient.Models;
using ZitadelClient.Api.Options;

public static class ListEverything
{
    public static async Task ReadAsync(Client client, string projectId, ListBrandingOptions? options)
    {
        Paginator<BrandingRevisionSummary, string?> list = client.Branding.ListBrandingPagesAsync(projectId, options);
        await foreach (BrandingRevisionSummary item in list)
        {
            Console.WriteLine(item);
        }
        await foreach (Page<BrandingRevisionSummary, string?> page in list.Pages())
        {
            Console.WriteLine($"{page.Items.Count} items, status {page.Result.StatusCode}");
        }
    }
}
```

The cursor you pass to the method is the starting position, and the next cursor of a page resumes the list: pass it as the starting cursor of a new call. The page size and every other parameter, option and header are repeated unchanged on each page request, and each page is an ordinary call with its own retries, timeout, redirects, authentication and redaction. An error on a later page is raised from the read that needed it, after the items of the earlier pages were delivered, and ends the iteration; the SDK never skips a page. A list ends when the next cursor is absent, `null` or empty, and an empty page with a next cursor continues. A page that returns the cursor that was just sent raises `PaginationException`, a direct child of `OpenAPIException`, after its items were delivered, instead of looping. There is no total limit and no collect-all: stop the loop with `break`.

How each style ends and resumes: an id list passes the `last_id` or `next_cursor` of each page as the starting cursor of the next request and ends when a declared `has_more` is false. An offset list starts at the offset you pass, sends the offset past the items it received on each next request, and ends on an empty page or when a declared `has_more` is false. A page-number list sends the page you pass, or none, and then asks for the page after each one, and ends on an empty page or when a declared `has_more` is false. A next URL list takes the URL in the body of each page, follows it only within the origin of the client, and ends when the property is absent, `null` or empty. A cursor, offset or page that does not advance raises `PaginationException` as a token cursor does.

A list that is followed by a `Link` header (`rel="next"`, RFC 8288) takes the next URL from the header of each response. A next URL that leaves the scheme, host or port of the client is refused with `PaginationException` and nothing, no credentials either, is sent to it; such a method has no starting cursor, so it cannot resume.

A list whose page body carries the next URL in a property (a next URL list) is followed in the same way as a `Link` list: the URL is taken from the body of each response, a next URL that leaves the scheme, host or port of the client is refused with `PaginationException`, nothing is sent to it, and such a method cannot resume from a saved position.

The generator finds a paged operation by its names and shape. The operation must be a GET with one JSON 2xx response, and it must match exactly one of these styles. A token cursor is one query parameter among `cursor`, `after`, `page_token`, `next_token`, `continuation_token` and `marker`, paired with a next-cursor property among `next_cursor`, `next_page_token`, `next_token`, `next_marker`, `next_continuation_token`, `continuation_token` and `next` of the same type. An id cursor is one query parameter among `starting_after`, `after_id` and `after`, paired with a boolean `has_more` and a string `last_id` or `next_cursor` property. A `Link` list has a `Link` header declared on the response. An offset list has an `offset` query parameter with a `limit`, and a page-number list has a `page` query parameter with one of `per_page`, `page_size`, `size` or `limit`. A next URL list has no cursor parameter and a string property with `format: uri` or `uri-reference`, or one named `next_url`, `next_uri`, `nextlink` or `next_link`, that is optional or nullable. An operation that matches more than one style is ambiguous, and one that is streamed is never paged; either keeps only its plain method, and the generation log names it and says why. The `x-fern-pagination` and `x-speakeasy-pagination` (cursor type) extensions are read as hints. The generator option `paginationOverrides` (a JSON object that maps an operation id to `none` or to `{style, requestParam, responseProperty, itemsProperty, hasMoreProperty}`, where the style is `token`, `link`, `id`, `offset`, `page` or `body`) wins over a hint and over inference, and `pagination=off` switches the feature off.

### Custom HTTP client

`TransportOptionsBuilder.HttpClient(...)` carries requests on your own
`HttpClient`, and `TransportOptionsBuilder.HttpMessageHandler(...)` wraps your
own handler in the SDK's client. The SDK keeps its timeout, `User-Agent`,
default headers and redirect policy on top and never disposes what you
supplied: you own its lifecycle. The supplied client or handler owns its proxy,
TLS and connection pool, so combining it with `Proxy`, `CaCertPath` or
`VerifySsl(false)` fails in `Build()` with an `ArgumentException`, and so does
a stock handler with `AllowAutoRedirect` turned on.

### Testing your code

Every API group has an interface (`IApplicationsApi`) and the client has one (`IClient`), so a test can replace the SDK with a hand-written fake: no mocking library, no network.

```csharp file
using System.Reflection;
using ZitadelClient;
using ZitadelClient.Api;

public class Fake : DispatchProxy
{
    public List<string> Calls { get; } = new();

    // A fake is any implementation of the interface; this one records every call it receives.
    protected override object? Invoke(MethodInfo? targetMethod, object?[]? args)
    {
        Calls.Add(targetMethod!.Name);
        return null;
    }
}

public static class FakeExample
{
    // Code under test takes the group interface, never the generated class.
    public static void Use(IApplicationsApi api) { }

    public static void Main()
    {
        var group = DispatchProxy.Create<IApplicationsApi, Fake>();
        Use(group);
    }
}
```

A new operation in the API adds a method to the interface, so a fake that implements the whole interface stops compiling after you regenerate; use a proxy like this one, or delegate to a base fake, so only the operation you fake is written.

### Per-call options

Every operation takes an optional options object (named after the operation, as in
`<Operation>Options`) that accepts eight per-call settings next to its parameters: `Timeout` (milliseconds,
greater than zero) replaces the transport timeout for that call, `MaxRetries` replaces
the retry limit (`0` turns retries off) and `Headers` adds request headers, sent after
the default and authentication headers and replacing a header of the same name.
Anything left null keeps the transport's setting. An operation with no parameters and
no security requirement has an options object too, with only these eight settings.
`RawQuery` appends query text after the encoded query parameters exactly as written, for a parameter the specification does not declare; it may hold only URL query characters and complete percent-encodings, and anything else is refused before the request is sent. `RawBody` adds fields to a JSON request body, `OmitHeaders` and `RequestUrl` are request controls, all as described below, and `ShouldRetry` is described under Automatic retries.

### Undocumented fields and endpoints

Send a field the document does not declare with `RawBody` in the per-call options: it is merged into the top level of a JSON object body after the documented properties, and a key with the name of a documented property replaces its value. Send a request to an endpoint the document does not describe with `RequestAsync` on the client: it goes through the same authentication, retries, hooks, timeout and errors as a documented call and returns the status, headers, raw body and decoded JSON of the response. An absolute URL gets the credential of the client only when its scheme, host and port are those of the base URL; `CredentialOrigins` allows other origins for one call.

```csharp file
using ZitadelClient;

public static class ExtraField
{
    public static async Task SendAsync(Client client)
    {
        await client.System.GetLiveAsync(
            options: new() { RawBody = new Dictionary<string, object?> { ["note"] = "extra" } });
    }
}
```

```csharp file
using ZitadelClient;

public static class UndocumentedEndpoint
{
    public static async Task SendAsync(Client client)
    {
        ApiResult<object?> result = await client.RequestAsync(
            "POST",
            "/widgets/search",
            query: new Dictionary<string, object?> { ["limit"] = 10 },
            body: new Dictionary<string, object?> { ["name"] = "bolt" },
            options: new RequestOptions { Timeout = 5000 });
        Console.WriteLine($"{result.StatusCode} {result.Data}");
    }
}
```

### Request controls

- **Leave out a default header.** `OmitHeaders = ["X-Team"]` in the per-call options sends one call as if neither the configuration nor the transport options held a default header of that name, in any case. A header you set on the call itself, and the credential, are still sent.
- **Call a URL the server returned.** `RequestUrl = url` in the per-call options runs an operation against an absolute `http` or `https` URL, such as a saved link or a delta link, and still returns its typed result. The URL takes the place of the base URL, the path and the documented query, so the path and query arguments of that call are not sent. The credential is sent only to the origin (scheme, host and port) of the base URL; your default headers are sent wherever the call goes. On a `...PagesAsync` method the URL is the first page.
- **Build a request without sending it.** Every operation has an `...AsRequestAsync` variant that returns a `BuiltRequest` with `Method`, `Url`, `Headers` and `Body`, for a batch or a sender of your own. It holds the credential, so do not log its headers. Nothing is sent, and the call hook is not called.
- **Read any response as a stream.** Every operation that returns a decoded body has a `...WithStreamingResponseAsync` variant that returns a `ByteStream` as soon as the headers arrive, with the body unread and undecoded. Close it when you are done.
- **Name an uploaded file.** `BodySource.OfFile("scan.pdf").WithFilename("invoice.pdf").WithContentType("application/pdf")` sets the filename and the media type of a multipart file part. Without them the part is sent under the name of its field.
- **Number the attempts.** `TransportOptions.Builder().AttemptHeader("X-Attempt-Number")` sends the number of the attempt on every send, `1` for the first, so a server can tell a retry from a first attempt. It is off by default.
- **Compress request bodies.** `TransportOptions.Builder().CompressRequests(true)` sends JSON, form and text bodies gzipped. Streamed and multipart bodies are sent as they are, and a body that a server refuses with 415 is sent once more uncompressed. It is off by default.

### Hooks and telemetry

One optional hook runs around every operation call. It can edit the request headers before the send and observe the status or the error afterwards, and it does nothing when none is set. It runs once per call, however many sends happen inside it (retries, the one replay after a `401`), once for the plain and the `WithHttpInfoAsync` variant alike, and also when you supply your own transport.

```csharp file
using ZitadelClient;

public static class TimingExample
{
    public static Client Create() =>
        Client.WithToken("https://api.example.com", "your-token", callHook: new TimingHook());
}

internal sealed class TimingObserver(CallInfo info) : ICallObserver
{
    public void Finish(CallOutcome outcome) =>
        Console.WriteLine(
            $"{info.OperationId} {outcome.StatusCode} {outcome.Duration.TotalMilliseconds} ms");
}

internal sealed class TimingHook : ICallHook
{
    public ICallObserver? Start(CallInfo info, IDictionary<string, string> headers)
    {
        headers["X-Caller"] = "billing";
        return new TimingObserver(info);
    }
}
```

`Start(info, headers)` runs after the headers are final (defaults, operation headers, per-call headers, authentication, cookies and the propagated trace context), so it can read and replace any of them; reuse the spelling a header already has. A header it sets is on every send of the call. `info` carries `OperationId` (as written in the spec), `Method`, `UrlTemplate`, `Url` (without query string and fragment), `ServerAddress` and `Clock` (the clock the client was built with). It returns the observer to call when the call ends, or `null`. `Finish(outcome)` runs exactly once on every way the call can end, with `StatusCode` (`0` when no response arrived), the lower-cased response `Headers` (`null` when no response arrived), the `Error` the caller receives (`null` on success) and `Duration` (the time from the moment `Start` returns to the end of the call, on the client's clock, so `Start`'s own time is excluded). An error thrown by `Start` reaches the caller unchanged, nothing is sent and `Finish` is not called; an error thrown by `Finish` is swallowed. The hook never changes the result or the error of the call. Combine several hooks with `ICallHook.Chain(first, second)`: they start in the order given and finish in the reverse order. `Start` and `Finish` run inline and must not block.

`OpenTelemetryCallHook` is the hook that records one span, one request count and one duration histogram per call with the OpenTelemetry API. It is built on the `ActivitySource` and `Meter` types of the base class library, so there is nothing to install: pass `new OpenTelemetryCallHook()`, and add the source and the meter named `ZitadelClient` to your OpenTelemetry setup (`AddSource` and `AddMeter`).

```csharp statements
using ZitadelClient;

using var client = Client.WithToken(
    "https://api.example.com", "your-token", callHook: new OpenTelemetryCallHook());
```

The span is named with the operation id, has kind client and carries `http.request.method`, `url.template`, `server.address`, `http.response.status_code` (only when a response arrived) and `error.type` (only on failure: the status code for a status of 400 or more, otherwise `timeout`, `network_error`, `serialization_error`, `cancelled` or `_OTHER`). The counter `http.client.request.count` (unit `{request}`) and the histogram `http.client.request.duration` (unit `s`) carry the same attributes; the histogram's own count equals the request count, and the histogram records the outcome's `Duration` in seconds. The instrumentation scope is the published package name and the SDK version. The hook writes `traceparent` itself, so it names the client span as its parent. No attribute carries a query string, a header value or a credential.

#### Retry notifications

The observer a hook returns can also take a retry notification. It is called before each wait with the number of the attempt that failed, the wait, the status code (0 when no response arrived) and the error. The number of attempts of a call is one more than the number of notifications.

```csharp file
using ZitadelClient;

public static class RetryExample
{
    public static Client Create() =>
        Client.WithToken("https://api.example.com", "your-token", callHook: new RetryLogHook());
}

internal sealed class RetryLogger(CallInfo info) : ICallObserver
{
    public void Retry(RetryInfo retry) =>
        Console.WriteLine(
            $"{info.OperationId} attempt {retry.Attempt} got {retry.StatusCode}, next in {retry.Delay.TotalMilliseconds} ms");

    public void Finish(CallOutcome outcome) =>
        Console.WriteLine($"{info.OperationId} {outcome.StatusCode}");
}

internal sealed class RetryLogHook : ICallHook
{
    public ICallObserver? Start(CallInfo info, IDictionary<string, string> headers) => new RetryLogger(info);
}
```

### Operation metadata

Every operation carries what the specification says about it: the operation id, the HTTP method, the path template, the tags, the summary, the deprecated flag, the security requirements (the schemes and scopes of each alternative) and the vendor extensions (`x-...`), each value as JSON text.

- **Call hook.** The call information that a hook is told holds these values: `OperationId`, `Method`, `UrlTemplate`, `Tags`, `Summary`, `Deprecated`, `Security` and `Extensions`.
- **Documentation.** The documentation comment of every operation method shows its tags, deprecation, security and extensions.
- **Annotation.** Every operation method carries `[OperationDetails]`, `[OperationSecurity]` and `[OperationExtension]` with the same values, readable with reflection.

To refuse the calls of operations with a tag such as `unsafe`, add a hook that throws when the call starts. Nothing is sent, and the caller receives the error.

```csharp file
using ZitadelClient;

public static class RefusalExample
{
    public static Client Create() =>
        Client.WithToken("https://api.example.com", "your-token", callHook: new RefuseUnsafe());
}

internal sealed class RefuseUnsafe : ICallHook
{
    public ICallObserver? Start(CallInfo info, IDictionary<string, string> headers) =>
        info.Tags.Contains("unsafe")
            ? throw new InvalidOperationException($"{info.OperationId} is tagged unsafe")
            : null;
}
```

To read the annotation:

```csharp file
using System.Reflection;
using ZitadelClient;

public static class AnnotationExample
{
    public static void Main()
    {
        using var client = Client.WithToken("https://api.example.com", "your-token");
        foreach (MethodInfo method in client.Applications.GetType().GetMethods())
        {
            OperationDetailsAttribute? details = method.GetCustomAttribute<OperationDetailsAttribute>();
            if (details is not null)
            {
                Console.WriteLine($"{details.OperationId} {string.Join(",", details.Tags)}");
            }
        }
    }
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

`Client.FromEnvironment()` reads the host from `ZITADEL_NEXT_GEN_BASE_URL` and the bearer
token from `ZITADEL_NEXT_GEN_TOKEN`, once, when the client is built; an empty value counts as unset.
The `host`, `token` and `tokenProvider` arguments win over the environment, and a
`tokenProvider` callback is called before every request, so a token refreshed elsewhere is
picked up. A missing host or credential fails the call that builds the client.

Each per-scheme authenticator reads its own credentials the same way. Every credential argument is
optional: an argument you pass wins, else the variable is read once, in the constructor, and an
empty value counts as unset. A credential that is neither passed nor set fails the constructor with
`InvalidOperationException` that names the variable. The bearer authenticators also take a
`tokenProvider` callback in place of a token, and it wins over the environment.

| Variable | Scheme | Credential |
|---|---|---|
| `ZITADEL_NEXT_GEN_CLIENT_ID` | `oauth2` | `clientId` |
| `ZITADEL_NEXT_GEN_CLIENT_SECRET` | `oauth2` | `clientSecret` |
| `ZITADEL_NEXT_GEN_REDIRECT_URI` | `oauth2` | `redirectUri` |
| `ZITADEL_NEXT_GEN_API_KEY` | `sessionCookie` | `apiKey` |

### Credentials per security scheme

The constructor of `Client` that takes a `host` has one optional argument for each security scheme of the API, named after the scheme. Each operation uses the credential of the first scheme in its own security requirement that you configured, and there is no per-call override. The single authenticator, when there is one, serves an operation none of your scheme credentials matches. An operation that declares no security never sends a credential.

### Cookie parameters

A cookie parameter is sent exactly as you give it when every character is a legal RFC 6265 cookie-octet: printable ASCII except space, double quote, comma, semicolon and backslash. A value with any other character fails with `ArgumentException` before any request is sent, so percent-encode such a value first. The SDK never encodes a cookie value for you.

### Errors

An `ApiException` and every subclass carry `RequestMethod` and `RequestPath` (the path
without its query string) next to `StatusCode` and `ResponseBody`. The message is what
the server sent, or `API returned status code 404` when it sent no words, and the text of `ToString()` names the request on its own
`Request: GET /items/7` line, right after the `HTTP status code` line. The query string is
left out so a key or token sent in it never reaches a log.

When a body fails to decode inside a nested value, the error text ends with the path of the property, such as `items[2].price`.

### Operations with several success responses

When an operation declares several 2xx responses with different schemas, it returns a union, and the body is decoded as the schema of the status code the server answered with, never by guessing from its shape. `IsVariant()` tells which schema it holds and `AsVariant()` reads it.

### Models

Model properties are `init`-only and each model is a C# `record`, so a model is never
changed after it is built: copy it with a `with` expression, `var next = item with { Name = "x" };`.
The copy is shallow, so a list or dictionary property still refers to the same collection.
A union (`oneOf`) wrapper is immutable too and is built with a typed factory, `Wrapper.FromVariant(value)`,
and read back with `IsVariant()` and `AsVariant()`. `Match` takes one function per
variant and returns the result of the one that holds, so a variant the document gains later
is a compile error and not a missed case.

### Closing the client

`client.Dispose()` closes the client, and closing it twice does nothing more. A `using` declaration disposes it for you. The client is marked closed at once, so a call that starts afterwards fails with `InvalidOperationException`. A call already in flight finishes, retries included, and the connections the SDK created are released when the last one ends. Streams that are still open are cancelled. The SDK never closes an `HttpClient` you supplied.

### Response compression

The client asks for `gzip, deflate, br` and decodes the response itself, so the body you read
is always the decoded one. A `Content-Encoding` it cannot decode fails with an `ApiException`
that carries the real status.

To decode an encoding the SDK has no codec for, register a decoder on the transport options: `TransportOptions.Builder().ContentDecoder("zstd", encoded => new ZstdSharp.Decompressor().Unwrap(encoded).ToArray())`. A decoder is a function from the encoded body bytes to the decoded bytes. On a buffered call the name is advertised in `Accept-Encoding` after the built-in codecs and a body sent with that encoding is decoded through your decoder, which replaces a built-in codec of the same name. A streamed call advertises only the built-in codecs. No codec library is bundled.

### Logging

The SDK logs nothing unless you add the logging hook: `Client.WithToken(host, token, callHook: new LoggingCallHook(logger))`. It writes to the `ILogger` you hand it, so the package depends on `Microsoft.Extensions.Logging.Abstractions`.

A call then writes one debug record when it ends, with the fields `operation.name`, `http.request.method`, `server.address`, `url.template`, `http.response.status_code`, `http.client.request.duration` (seconds), `http.request.attempts` (one more than the retries; the replay after a `401` is not counted), `http.request.body.size` (bytes before compression; none for a streamed or multipart body), `http.response.body.size` (the `Content-Length`), `http.response.content_type`, `error.type`, `http.response.request_id` (the `x-request-id` the server sent) and `trace_id`; a field with no value is left out. Each retry writes one warning record before its wait, with the first four of those fields, the status, `trace_id`, `retry.reason` (`timeout`, `rate_limit`, `status` or `network_error`), `retry.attempt` and `retry.delay` (seconds). At trace level it also writes the names of the headers, never their values. The only header values in a record are the media type, the `Content-Length` and the `x-request-id` of the response. No record holds any other header value, a query string, a body, the URL that was sent or a credential, and a failure is not logged as an error, because you receive it.

A hook of your own reads the size of the request body from `outcome.RequestBodySize`. The fields that a span also has are named like the attributes of the OpenTelemetry hook. Put the logging hook after that one in `ICallHook.Chain`, and `trace_id` is the trace of the call. The SDK does not use the OpenTelemetry logs API: connect `Microsoft.Extensions.Logging` to OpenTelemetry in your application.

### Configuration and transport options

`Configuration` holds what belongs to the API (the base URL and the default headers) and `TransportOptions` holds how bytes travel (proxy, TLS, timeout, retries and redirects). They stay two objects on purpose: one transport can serve several APIs, and one API can be reached through different transports.

### Default query parameters

`new Client(host, defaultQueryParams: map)` (or `Configuration.Builder().DefaultQueryParams(map)`) sets query parameters once for every request, for example a tenant or an API version. A value is a string, a number, a boolean or a list of them, and a parameter the call sends itself under the same name wins. Like a default header it goes to every URL the client calls, and never to the OAuth2 token endpoint or the OpenID Connect discovery document.

### Versioning

The version of this package is `0.0.1`. It is the version the generator was given and is not derived from the API document, so raise it when you generate from a changed document. The package follows semantic versioning: the clients, the options, the models and the errors are its public API. The oldest supported runtime is under Requirements, and it moves up when that release reaches its end of life.

## Development

The package has a `Makefile` with a target for each step below.

### Build

```bash
dotnet build
```

### Test

```bash
dotnet test
```

### Format and lint

```bash
# Apply formatting (CSharpier + dotnet format)
make format
# or directly:
dotnet csharpier format .
dotnet format --severity warn

# Verify formatting without writing changes
make lint
# or directly:
dotnet csharpier check .
dotnet format --verify-no-changes --severity warn

# Run the Roslyn analyzers with warnings as errors
make analyze
# or directly:
dotnet build --no-restore /warnaserror
```

### Dependency audit

```bash
make audit
```

Fails when a direct or transitive NuGet package has a known vulnerability (`dotnet list package --vulnerable --include-transitive`).

### Package

- Name: `ZitadelClient`
- Version: `0.0.1`
- License: MIT

The package follows semantic versioning: a patch release only fixes bugs, a minor
release only adds members, and a major release may change the public API. The
package targets .NET 10 or newer, and a runtime that reaches its end of support is
dropped from the supported set in a major release. The XML documentation file and
symbol package (`.snupkg`) ship with it, so IntelliSense and the debugger show the
summaries and the sources.

## Platform notes

**Native AOT, trimming and Blazor WebAssembly.** This SDK works in applications published with **`PublishAot`**
and with **`PublishTrimmed`** (Release Blazor WebAssembly, single-file deployments, etc.), and adds no
trim or AOT warning to the publish. It reads and writes JSON through metadata that the `System.Text.Json`
source generator makes when the SDK is compiled, for every type the API document names, so it needs no
reflection.

An application published this way has no reflection for JSON, so a value of a type the document does not
name has no metadata: a class, an anonymous object or a list of a type
no operation uses, such as `List<double>`, put in a free-form value, or a type argument of
`GetTypedErrorBody<T>()` that is no model of this SDK, fails with a `SerializationException`. Put a
`Dictionary<string, object>`, a `List<object>` or a `JsonNode` in a free-form value instead. An application
that runs on the JIT reads such a type by reflection.

**Enum string forms.** A generated enum is a native C# `enum`, so `ToString()` and string interpolation give
the member name (`Color.Red` prints `Red`), not the value on the wire (`red`). The
wire value is written and read only by the enum's JSON converter; do not build
URLs or log lines from `ToString()` when you need the wire value.

## Caveats

### Decimal precision

`format: number` and `format: decimal` fields map to .NET's `decimal`,
a base-10 type that represents monetary values exactly — `0.1m + 0.2m`
is `0.3m`, with no binary rounding error. Arithmetic on prices,
balances, and other money-typed fields is safe.

`format: float` and `format: double` are different: they map to the
binary floating-point types `float` and `double`, so values like
`0.1 + 0.2` evaluate to `0.30000000000000004`. Do not use those
formats for money. If a numeric field carries currency, model it as
`format: number` (decimal) in the spec, or parse the raw response body
yourself and convert to `decimal`.

`format: int64` is unaffected — .NET's `long` natively represents the
full 64-bit range without precision loss.

### Optional and nullable

A property that is optional and a property that is nullable are both a nullable type (`T?`), so a missing key and an explicit `null` read the same once decoded, and neither is written back. A property that is required and nullable must be present when decoding and is always written, as `null` when it has no value. A required nullable query parameter is kept the same way: when its value is `null` the key is still sent, with an empty value (`?key=`).

### Unknown enum values and discriminators

An enum value the document does not list, and a discriminator value that maps to no schema, fail loudly with `SerializationException` when a response is decoded. They are never replaced by a default or kept as a raw value, so generate the SDK again when the API adds a value.

### Response headers

Every line of a header the server repeats is kept as its own value, in the order received, and nothing is joined. Names match without regard to case. `GetValues(name).FirstOrDefault()` returns the first value and `GetValues(name)` returns every value, so a `Set-Cookie` whose `Expires` contains a comma comes back intact.

### Schema constraints

The constraints `pattern`, `minLength`, `maxLength`, `minimum`, `maximum`,
`multipleOf`, `minItems` and `maxItems` are validated by the server, and by
the generated models only where the C# model layer does it natively:
System.Text.Json enforces required members, integer ranges and wire types,
and nothing else. The SDK does not check the remaining keywords before the
request is sent.

A `uniqueItems` array is held in a `HashSet<T>` and written in a defined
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

`mutualTLS` security schemes produce no authenticator. Configure the client certificate on your own `HttpClient` and pass it as described under Custom HTTP client.

### Conditional-required validation (`dependentRequired` / `dependentSchemas`)

JSON Schema 2019-09 keywords for "if field X is present, field Y is
also required" are **not enforced** by this SDK. No mainstream
OpenAPI client codegen implements them. The server is the authoritative
validator; if you want client-side checking, plug in a JSON Schema
validator library for your language.

### SOCKS proxies

`TransportOptionsBuilder.Proxy(...)` accepts only `http://` and `https://` URLs.
Passing a `socks://`, `socks4://`, or `socks5://` scheme is rejected
with an `ArgumentException` when `Build()` is called. SOCKS support would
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
