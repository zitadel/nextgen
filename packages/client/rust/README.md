# Zitadel NextGen SDK

Auto-generated Rust SDK client for the Zitadel NextGen API.

## API information

- **License:** MIT (https://spdx.org/licenses/MIT.html)

## Requirements

- Rust **1.89+** (MSRV; Rust edition 2021)
- `cargo` (ships with Rust)

## Installation

Add the dependency to your `Cargo.toml`:

```toml
[dependencies]
zitadel-client = "0.0.1"
```

## Usage

```rust statements
use zitadel-client::Client;

let host = std::env::var("ZITADEL_NEXT_GEN_BASE_URL")?;
let token = std::env::var("ZITADEL_NEXT_GEN_TOKEN")?;
let client = Client::with_token(Some(&host), Some(&token), None)?;
let result = client.system.get_live(None).await;
client.close();
result?;
```

Every operation is an `async` method on a typed API group, for example
`client.applications`; call it with `.await`. Every operation returns
`Result<T, zitadel-client::Error>`, a `#[non_exhaustive]` enum with one variant
per kind of error, such as `Error::NotFound`, `Error::Network` and
`Error::TooManyRequests`, and `Error::Other` for anything else. It implements
`std::error::Error`, so `?` works, and `api_error()` returns the `ApiException` of
any HTTP failure. `NetworkException` and `NetworkTimeoutException` mean no HTTP
response arrived, and `TooManyRequestsException` is HTTP 429. See
[SKILLS.md](SKILLS.md) for authentication, servers and error handling.

### Raw responses

Every operation has a `..._with_http_info` variant returning an `ApiResult<T>`
with `status_code()`, `data()`, `raw_body()` and the lower-cased `headers()`.
It is the way to read a response header.
An operation whose success response declares headers also has a
`<Operation>ResponseHeaders` type;
`<Operation>ResponseHeaders::from_headers(result.headers())` reads them in their
declared types.
A 4xx, 5xx or default response that declares headers has its own
`<Operation><Status>ResponseHeaders` type, where the status is the code (404),
Client for 4XX, Server for 5XX or Default, read the same way from the error's
response headers.

### Timeouts

`TransportOptions::builder().timeout(Some(5000))` sets one end-to-end budget in milliseconds for the whole call: the connection, every redirect, every retry and the response body. A call that exceeds it fails with `NetworkTimeoutException`. The default is 60000 ms, and `None` waits indefinitely.

`TransportOptions::builder().max_response_bytes(Some(n))` bounds a buffered response body to `n` bytes (off by default): a body that passes it, on the wire or once decompressed, fails with `ResponseTooLargeException` and is never retried. A streamed response is not bounded by it.

### Automatic retries

A failed call is sent again up to `max_retries` times, two by default;
`TransportOptions::builder().max_retries(0)` turns retries off. The call is
retried after a network error that happened before a response, and after a
response with status 408, 409, 429 or 500-599 (not 501). The wait starts at
0.5 s, doubles up to 8 s, and carries up to 25% jitter. A `Retry-After` header
(seconds or an HTTP date) replaces the wait, up to 60 s. A `Retry-After-Ms` header (milliseconds, at most 60 seconds) is read before it, and an `X-Should-Retry` header of `true` or `false` overrides the status list for a status of 400 or more. Every retry is a fresh
request with its authentication headers applied again, and all of them share
the one end-to-end `timeout`: a retry that would not fit in what is left is not
made, and the last failure is returned. A call with a single-use `BodySource`, or a multipart body with a
single-use file part, is never retried, and dropping the future cancels the wait between attempts. Retries
apply to the generated operations; a request sent straight through
`DefaultApiClient` is not retried.

`should_retry` in the per-call options decides for one call. It is given the failed attempt (a `RetryInfo`) and whether the SDK would send it again, and its answer replaces that decision: `false` stops, `true` retries a status or a dropped connection the SDK would not retry. It is asked only while a retry is still possible, so `max_retries`, the timeout and a single-use body keep their limits, and it is not asked after a timeout or for a 401, which the credential renewal answers. A panic in it unwinds to the caller. An operation whose document turns retries off (`x-fern-retries` with `disabled: true`) is sent once, whatever the options say.

`TransportOptions::builder().clock(Arc::new(clock))` injects the clock the SDK reads time from and waits on: an `Arc<dyn Clock>` (by default `SystemClock`) that supplies the time for token expiry, `Retry-After` dates and call deadlines, and the waits for retries and reconnects. A test passes a clock it moves forward itself, so nothing waits in real time. `TransportOptions::builder().jitter(false)` turns off the random jitter on retry waits, which is on by default, so each wait is exactly the computed delay.

### Idempotency key

Name an idempotency header in the transport options and the SDK adds one generated key to every call whose method is not GET, HEAD, OPTIONS or TRACE. The key is made once per call and every retry sends the same value. A key you send yourself, in the default or the per-call headers, is kept and repeated the same way. The option is `TransportOptions::builder().idempotency_header("Idempotency-Key")`, and it is off by default.

### Expired tokens

When an OAuth2 or OpenID Connect call is answered with 401, the cached access token is dropped (the refresh token is kept) and the request is sent once more with fresh headers. A second 401 is reported as `UnauthorizedException`. A single-use body, or a multipart body with a single-use file part, is not sent again. API key, basic and bearer authenticators never send a request again unless a challenge callback gives new credentials, and a call that carries its own `Authorization` header is never sent again.

### Saving and revoking a token

An OAuth2 or OpenID Connect authenticator keeps its token in memory. To use it again in a later process, save the token that `set_token_listener` hands you after every grant and refresh, and give it to `restore_token` before the first call. `set_token_params` adds parameters such as `audience` to every token request. `revoke_token` ends the token at the revocation URL of the server (RFC 7009) and forgets it, for a sign-out. The URL is the argument of the call, or else the one set with `set_revocation_url`, which starts as the `x-revocation-url` of the security scheme; with neither, the call fails and nothing is sent. A refused revocation keeps the token, so the call can be repeated.

### Step-up authentication

An API can refuse a call and say what would make it succeed: `insufficient_user_authentication` asks the user to sign in again, with a stronger method or more recently (RFC 9470), and `insufficient_scope` asks for a token with more scopes (RFC 6750). Set a challenge callback on the authenticator to answer it. The callback is given the challenge of the `WWW-Authenticate` header, the description of the call and a client for the authorization server. When it returns an authenticator, the SDK sends the call once more with those credentials and keeps them for later calls. When it returns nothing, the caller gets the error of the API.

```rust file
use std::future::Future;
use std::pin::Pin;
use std::sync::Arc;

use zitadel-client::auth::{Authenticator, BearerAuthenticator};
use zitadel-client::Error;
use zitadel-client::Client;

/// Your own sign-in: it sends the user to the authorization server and returns the new access token.
type SignIn = Arc<
    dyn Fn(
            Option<String>,
            Option<u32>,
            Option<String>,
        ) -> Pin<Box<dyn Future<Output = Result<String, Error>> + Send>>
        + Send
        + Sync,
>;

fn create_step_up_client(host: &str, token: &str, sign_in: SignIn) -> Result<Client, Error> {
    let authenticator = BearerAuthenticator::new(host, token)?;
    let host = host.to_string();
    authenticator.set_challenge_callback(Some(Arc::new(move |challenge, _call, _auth_server| {
        let (host, sign_in) = (host.clone(), sign_in.clone());
        Box::pin(async move {
            let error = challenge.error.as_deref();
            // Any other challenge keeps its error.
            if !matches!(error, Some("insufficient_user_authentication" | "insufficient_scope")) {
                return Ok(None);
            }
            let new_token = sign_in(challenge.acr_values, challenge.max_age, challenge.scope).await?;
            Ok(Some(Arc::new(BearerAuthenticator::new(&host, new_token)?) as Arc<dyn Authenticator>))
        })
    })));
    Ok(Client::new(Box::new(authenticator), None))
}
```

Calls that meet the same challenge at the same time wait for one run of the callback and share its answer, and the time it takes does not count against the timeout of the call. An error it raises reaches the caller. A call is sent again once at most, and never when its body can be sent only once or when it carries its own `Authorization` header. When the API later refuses the new credentials with 401 and the callback returns nothing, the authenticator goes back to its own. The callback must not use the client it answers for.

### Client-initiated backchannel authentication (CIBA)

With CIBA the user approves a sign-in on another device, such as a phone, while the call waits. The SDK has no authenticator for it, because an OpenAPI document cannot describe it, but a challenge callback is enough to build one. The callback below asks the authorization server to contact the user, then polls the token endpoint at the pace the server sets and returns the new token. Set it on the authenticator as in the section above. The client it is given posts forms over the transport of the SDK, with its proxy, TLS and timeout settings, sends each form once and raises the OAuth 2 server error for a refusal. The recipe waits through the call, so a test can replace the wait.

```rust file
use std::collections::HashMap;
use std::sync::Arc;
use std::time::Duration;

use zitadel-client::auth::{
    AuthServerClient, AuthenticationChallenge, Authenticator, BearerAuthenticator, ChallengeCallback,
};
use zitadel-client::{CallInfo, Error, JsonValue};

struct BackchannelSignIn {
    host: String,
    backchannel_url: String,
    token_url: String,
    client_id: String,
    client_secret: String,
    login_hint: String,
}

impl BackchannelSignIn {
    fn callback(self) -> ChallengeCallback {
        let sign_in = Arc::new(self);
        Arc::new(move |challenge, call, auth_server| {
            let sign_in = sign_in.clone();
            Box::pin(async move { Ok(sign_in.answer(challenge, call, auth_server).await?) })
        })
    }

    async fn answer(
        &self,
        challenge: AuthenticationChallenge,
        call: CallInfo,
        auth_server: AuthServerClient,
    ) -> Result<Option<Arc<dyn Authenticator>>, Error> {
        // Any other challenge keeps its error.
        if challenge.error.as_deref() != Some("insufficient_user_authentication") {
            return Ok(None);
        }

        // Ask the authorization server to contact the user.
        let mut request = HashMap::from([
            ("client_id".to_string(), self.client_id.clone()),
            ("client_secret".to_string(), self.client_secret.clone()),
            ("login_hint".to_string(), self.login_hint.clone()),
            ("scope".to_string(), "openid".to_string()),
            ("binding_message".to_string(), format!("Approve {}", call.operation_id)),
        ]);
        if let Some(acr_values) = challenge.acr_values {
            request.insert("acr_values".to_string(), acr_values);
        }
        let started = auth_server.post_form(&self.backchannel_url, &request).await?;

        // Poll the token endpoint until the user has answered.
        let text = |value: Option<&JsonValue>| value.and_then(JsonValue::as_str).unwrap_or_default().to_string();
        let poll = HashMap::from([
            ("grant_type".to_string(), "urn:openid:params:grant-type:ciba".to_string()),
            ("auth_req_id".to_string(), text(started.get("auth_req_id"))),
            ("client_id".to_string(), self.client_id.clone()),
            ("client_secret".to_string(), self.client_secret.clone()),
        ]);
        let interval = started.get("interval").and_then(JsonValue::as_i64);
        let mut interval = interval.and_then(|seconds| u64::try_from(seconds).ok()).unwrap_or(5);
        loop {
            call.clock.sleep(Duration::from_secs(interval)).await;
            let refusal = match auth_server.post_form(&self.token_url, &poll).await {
                Ok(token) => {
                    let new_token = text(token.get("access_token"));
                    return Ok(Some(Arc::new(BearerAuthenticator::new(&self.host, new_token)?)));
                }
                Err(Error::OAuth2Server(refusal)) => refusal,
                Err(error) => return Err(error),
            };
            let code = refusal.code().unwrap_or_default();
            if code == "slow_down" {
                // The server asks for five more seconds between two polls.
                interval += 5;
            } else if code == "expired_token" {
                // The user did not answer in time, so the caller gets the error of the API.
                return Ok(None);
            } else if code != "authorization_pending" {
                // Any other refusal, such as access_denied, reaches the caller.
                return Err(Error::OAuth2Server(refusal));
            }
        }
    }
}
```

### Request id

The SDK sends no request id by default. `TransportOptions::builder().inject_request_id(true)` adds a unique `X-Request-ID` header to every request unless you set your own (header names are matched case-insensitively). Quote it when you report a problem with a call.

### Cancellation

A call is cancelled the way every async Rust call is, by dropping its future, or
by wrapping it in `tokio::time::timeout` or `tokio::select!`. A
`CancellationToken` (re-exported from tokio-util) set with
`TransportOptionsBuilder::cancellation_token` cancels every call of the client:
a call in flight fails with `CancelledException` ("The call was cancelled") and a
call that starts after the cancel sends nothing. It covers a streamed body for
its whole life: cancelling it while the body is open aborts the connection, and
the next read raises the same error. To bound how long a call can take
without that, set the request timeout on `TransportOptions`; a call that
exceeds it fails with `NetworkTimeoutException`. Cancellation is never reported as
`NetworkTimeoutException`.

### Streaming

An operation whose success response is binary (an octet stream, an image, `type: string, format: binary`) returns a `ByteStream` instead of the whole body in memory, so a large download never has to fit in memory. The call returns as soon as the response headers arrive, and the body is read as you consume it. A `ByteStream` has the status code, the lower-cased headers and an idempotent `close()` that aborts the connection instead of draining it, so close it when you stop early (dropping it does the same). `read_all()` reads the rest into memory and leaves the stream closed.

The call `timeout` covers the wait for the response headers and stops there. `idle_timeout` (in `TransportOptions`, default 60 seconds, `Some(0)` or `None` disables it) bounds the gap between two reads of the body and raises `NetworkTimeoutException`. Retries, redirects, token refresh and the error contract apply up to the headers exactly as for a buffered call; a request is never retried after the first body byte, and a non-2xx status raises the usual typed error with its body read up to 64 KiB and never returns a stream. A connection reset, or a body that ends before its declared `Content-Length`, raises `StreamException`, a `NetworkException` with status 0. `client.close()` cancels the streams that are still open, and their next read raises the closed-client error. A custom transport that does not implement `send_streaming` fails a stream call with the `Unsupported` I/O error naming it, and its buffered calls keep working.

An operation whose request body is raw binary (`type: string, format: binary`) takes a `BodySource` instead of buffering the bytes, so a large upload never has to fit in memory. A `BodySource` is replayable, made with `BodySource::from_bytes(bytes)`, `BodySource::from_path(path)` or `BodySource::from_factory(factory)` (a factory that opens a fresh stream each time), or single use, made with `BodySource::once(stream)`. The body is sent as it is read: a known length (bytes, a file, or a length you pass) goes out as `Content-Length` and an unknown length is sent chunked. A replayable body is read again for a retry after a 5xx, a 429 or a network error and for a 307 or 308 redirect. A single-use body is never retried, so the original error is raised unchanged, and a 307 or 308 is refused with `Refusing to replay a streamed request body`; it is never buffered to make a replay possible. The SDK never closes a stream you pass to `once` and closes the streams it opens itself from a file or a factory. A 401 that refreshes the token follows the same rule, and an event stream request with a single-use body is never reconnected. A multipart file part is a `BodySource` too, and it is streamed: the parts are sent in order and each file part is read from its source as the body is sent, never held whole in memory, with `Content-Length` when every part's length is known and chunked otherwise. A multipart body is sent again for a retry, a redirect or a token refresh only when every file part is replayable.

An operation whose success response is JSON Lines (`application/x-ndjson`, `application/jsonl`, `application/jsonlines`), a JSON text sequence (`application/json-seq`, or a `+json-seq` type such as `application/geo+json-seq`) or server-sent events (`text/event-stream`) has no buffered method. It has a `<operation>_stream` method that takes the operation's parameters, its options object and a trailing `StreamOptions`, and returns a `JsonLinesStream<T>` of the schema type or an `SseStream<T>` of `ServerSentEvent<T>` (`id`, `event`, `data`, `retry` and the raw `data` text; `T` is the schema of the `data`, or a string). Iterate it, and close it when you stop early. A JSON Lines line or JSON sequence record that does not decode or is `null`, and a line or event longer than `max_event_bytes` (1 MiB), raise `SerializationException` and end the stream. A JSON sequence record starts with the RS byte (0x1E) and may span lines; a body with no RS byte is an error naming record 1.

An event stream reconnects when the connection ends, fails or stays silent for the idle timeout: it asks again with fresh headers and `Last-Event-ID`, waits the server's `retry` value or `reconnect_delay` (1 second, doubling to 30 seconds with jitter), and raises the last failure after `max_reconnects` failures in a row without an event (5; 0 for a request with a body; `-1` is unlimited). It never reconnects after a 204, a status other than 408, 429 and 5xx, a response that is not `text/event-stream`, a cancellation or `client.close()`. An event named `error` raises `ApiException` with the response status and the data as its body, and a comment line such as a heartbeat counts as activity for the idle timeout. The generator option `sseTerminator` names a data value (such as `[DONE]`) that ends the stream and is not delivered. `StreamOptions` also takes `idle_timeout` and `last_event_id`.

### Pagination

An operation that returns a list one page at a time has a `<operation>_pages` method next to its plain method. It takes the same parameters in the same order and returns a `Paginator<T, C, B>`, where `T` is the item type, `C` is the type of the cursor parameter and `B` is the type of the page body. The method sends no request: the first request goes out when you first read an item or a page, and each next request goes out only when you ask for more, so stopping early sends nothing further and leaves nothing to close. Call `items()` for a `Stream` of the items, or call `pages()` for a `Stream` of `Page<T, C, B>` values with `items()`, `next_cursor()` and `result()`, the same `ApiResult` that the `_with_http_info` variant returns, so the status and headers stay reachable. Iterating again starts again from the starting position.

```rust file
use futures_util::StreamExt as _;

use zitadel-client::Client;

async fn read_everything(
    client: &Client,
    project_id: String,
) -> Result<(), zitadel-client::Error> {
    let list = client.branding.list_branding_pages(project_id, None);
    let mut items = list.items();
    while let Some(item) = items.next().await {
        println!("{:?}", item?);
    }
    let mut pages = list.pages();
    while let Some(page) = pages.next().await {
        let page = page?;
        println!("{} items, status {}", page.items().len(), page.result().status_code());
    }
    Ok(())
}
```

The cursor you pass to the method is the starting position, and the next cursor of a page resumes the list: pass it as the starting cursor of a new call. The page size and every other parameter, option and header are repeated unchanged on each page request, and each page is an ordinary call with its own retries, timeout, redirects, authentication and redaction. An error on a later page is raised from the read that needed it, after the items of the earlier pages were delivered, and ends the iteration; the SDK never skips a page. A list ends when the next cursor is absent, `null` or empty, and an empty page with a next cursor continues. A page that returns the cursor that was just sent raises `PaginationException`, a direct child of `OpenAPIException`, after its items were delivered, instead of looping. There is no total limit and no collect-all: use `StreamExt::take`.

How each style ends and resumes: an id list passes the `last_id` or `next_cursor` of each page as the starting cursor of the next request and ends when a declared `has_more` is false. An offset list starts at the offset you pass, sends the offset past the items it received on each next request, and ends on an empty page or when a declared `has_more` is false. A page-number list sends the page you pass, or none, and then asks for the page after each one, and ends on an empty page or when a declared `has_more` is false. A next URL list takes the URL in the body of each page, follows it only within the origin of the client, and ends when the property is absent, `null` or empty. A cursor, offset or page that does not advance raises `PaginationException` as a token cursor does.

A list that is followed by a `Link` header (`rel="next"`, RFC 8288) takes the next URL from the header of each response. A next URL that leaves the scheme, host or port of the client is refused with `PaginationException` and nothing, no credentials either, is sent to it; such a method has no starting cursor, so it cannot resume.

A list whose page body carries the next URL in a property (a next URL list) is followed in the same way as a `Link` list: the URL is taken from the body of each response, a next URL that leaves the scheme, host or port of the client is refused with `PaginationException`, nothing is sent to it, and such a method cannot resume from a saved position.

The generator finds a paged operation by its names and shape. The operation must be a GET with one JSON 2xx response, and it must match exactly one of these styles. A token cursor is one query parameter among `cursor`, `after`, `page_token`, `next_token`, `continuation_token` and `marker`, paired with a next-cursor property among `next_cursor`, `next_page_token`, `next_token`, `next_marker`, `next_continuation_token`, `continuation_token` and `next` of the same type. An id cursor is one query parameter among `starting_after`, `after_id` and `after`, paired with a boolean `has_more` and a string `last_id` or `next_cursor` property. A `Link` list has a `Link` header declared on the response. An offset list has an `offset` query parameter with a `limit`, and a page-number list has a `page` query parameter with one of `per_page`, `page_size`, `size` or `limit`. A next URL list has no cursor parameter and a string property with `format: uri` or `uri-reference`, or one named `next_url`, `next_uri`, `nextlink` or `next_link`, that is optional or nullable. An operation that matches more than one style is ambiguous, and one that is streamed is never paged; either keeps only its plain method, and the generation log names it and says why. The `x-fern-pagination` and `x-speakeasy-pagination` (cursor type) extensions are read as hints. The generator option `paginationOverrides` (a JSON object that maps an operation id to `none` or to `{style, requestParam, responseProperty, itemsProperty, hasMoreProperty}`, where the style is `token`, `link`, `id`, `offset`, `page` or `body`) wins over a hint and over inference, and `pagination=off` switches the feature off.

### Custom HTTP client

`TransportOptions::builder().http_client(client)` sends every request through a
`reqwest::Client` you built yourself (a custom connector, a shared pool, a test
double), and so does the client's
`with_http_client(authenticator, client, transport_options)` constructor. The SDK defaults (timeout,
`User-Agent`, request ids, default headers, redirect handling) still apply on
top. Build the client with `reqwest::redirect::Policy::none()` so the SDK's own
redirect handling stays in charge. You own the client's lifecycle: the SDK never
shuts it down. Setting a proxy, a CA certificate or `verify_ssl(false)` on
`TransportOptions` together with a supplied client fails with
`ConfigurationException::InvalidArgument`, because those belong to the client you
built.

### Testing your code

Every API group has an interface (`ApplicationsApiTrait`) and the client has one (`ClientTrait`), so a test can replace the SDK with a hand-written fake: no mocking library, no network.

```rust file
use zitadel-client::api::ApplicationsApiTrait;

// Code under test takes the group trait, never the generated struct.
fn use_group<A: ApplicationsApiTrait>(_api: &A) {}

// A fake implements the trait; the compiler lists the operations it still has to implement.
// use_group(&MyFake);
```

A new operation in the API adds a method to the trait, so a fake that implements the whole trait stops compiling after you regenerate; keep the fake in one place, or wrap the generated type and forward the operations you do not fake, so only the operation you fake is written.

### Per-call options

Every operation takes an `options` argument (`Option<&...Options>`), including an
operation with no parameters and no security. Besides the operation's own
optional parameters it carries eight settings for that one call: `timeout(Duration)` replaces the client's end-to-end timeout (zero is
refused with `ConfigurationException::InvalidTimeout`), `max_retries(u32)` replaces
its retry budget (`0` turns retries off), `header(name, value)` adds a header
that wins over the client's default headers and the operation's header
parameters, `raw_query(&str)` sets query text for the call, `raw_body(Vec<(String, JsonValue)>)` adds fields to the JSON body, `omit_headers(&[&str])` and `request_url(&str)` are described under Request controls, and `should_retry` under Automatic retries. Authentication headers are applied after the headers.
`raw_query` appends query text after the encoded query parameters exactly as written, for a parameter the specification does not declare; it may hold only URL query characters and complete percent-encodings, and anything else is refused before the request is sent.

### Undocumented fields and endpoints

Send a field the document does not declare with `raw_body` in the per-call options: it is merged into the top level of a JSON object body after the documented properties, and a key with the name of a documented property replaces its value. Send a request to an endpoint the document does not describe with `request` on the client: it goes through the same authentication, retries, hooks, timeout and errors as a documented call and returns the status, headers, raw body and decoded JSON of the response. An absolute URL gets the credential of the client only when its scheme, host and port are those of the base URL; `credential_origins` allows other origins for one call.

```rust statements
use zitadel-client::api::options::*;
use zitadel-client::{JsonValue, Client};

let host = std::env::var("ZITADEL_NEXT_GEN_BASE_URL")?;
let token = std::env::var("ZITADEL_NEXT_GEN_TOKEN")?;
let client = Client::with_token(Some(&host), Some(&token), None)?;
let options = GetLiveOptions::new()
    .raw_body(vec![("source".to_string(), JsonValue::from_json_str(r#""import""#)?)]);
let result = client.system.get_live(Some(&options)).await;
result?;
client.close();
```

```rust statements
use zitadel-client::{JsonValue, Client, RequestOptions};

let host = std::env::var("ZITADEL_NEXT_GEN_BASE_URL")?;
let token = std::env::var("ZITADEL_NEXT_GEN_TOKEN")?;
let client = Client::with_token(Some(&host), Some(&token), None)?;
let query = vec![("limit".to_string(), JsonValue::from_json_str("10")?)];
let body = JsonValue::from_json_str(r#"{"name":"Rex"}"#)?;
let result = client
    .request("POST", "/v1/undocumented", Some(&query), None, Some(&body), Some(RequestOptions::new().max_retries(1)))
    .await?;
println!("{} {:?}", result.status_code(), result.data());
client.close();
```

### Request controls

- **Leave out a default header.** `omit_headers(&["X-Team"])` on the options sends one call as if neither the configuration nor the transport options held a default header of that name, in any case. A header you set on the call itself, and the credential, are still sent.
- **Call a URL the server returned.** `request_url(&url)` on the options runs an operation against an absolute `http` or `https` URL, such as a saved link or a delta link, and still returns its typed result. The URL takes the place of the base URL, the path and the documented query, so the path and query arguments of that call are not sent. The credential is sent only to the origin (scheme, host and port) of the base URL; your default headers are sent wherever the call goes. On a `..._pages` method the URL is the first page.
- **Build a request without sending it.** Every operation has an `..._as_request` variant that returns a `BuiltRequest` with `method`, `url`, `headers` and `body`, for a batch or a sender of your own. It holds the credential, so do not log its headers. Nothing is sent, and the call hook is not called.
- **Read any response as a stream.** Every operation that returns a decoded body has a `..._with_streaming_response` variant that returns a `ByteStream` as soon as the headers arrive, with the body unread and undecoded. Close it when you are done.
- **Name an uploaded file.** `BodySource::from_path("scan.pdf").with_filename("invoice.pdf").with_content_type("application/pdf")` sets the filename and the media type of a multipart file part. Without them the part is sent under the name of its field.
- **Number the attempts.** `TransportOptions::builder().attempt_header("X-Attempt-Number")` sends the number of the attempt on every send, `1` for the first, so a server can tell a retry from a first attempt. It is off by default.
- **Compress request bodies.** `TransportOptions::builder().compress_requests(true)` sends JSON, form and text bodies gzipped. Streamed and multipart bodies are sent as they are, and a body that a server refuses with 415 is sent once more uncompressed. It is off by default.

### Hooks and telemetry

One optional hook runs around every operation call. It can edit the request headers before the send and observe the status or the error afterwards, and it does nothing when none is set. It runs once per call, however many sends happen inside it (retries, the one replay after a `401`), once for the plain and the `_with_http_info` variant alike, and also when you supply your own transport.

```rust file
use std::collections::HashMap;
use std::sync::Arc;
use zitadel-client::{CallHook, CallInfo, CallObserver, CallOutcome, ConfigurationException};
use zitadel-client::Client;

struct Timing;
struct Finish {
    operation_id: String,
}

impl CallHook for Timing {
    fn start(&self, info: &CallInfo, headers: &mut HashMap<String, String>) -> Option<Box<dyn CallObserver>> {
        headers.insert("X-Caller".to_string(), "billing".to_string());
        Some(Box::new(Finish { operation_id: info.operation_id.clone() }))
    }
}

impl CallObserver for Finish {
    fn finish(self: Box<Self>, outcome: &CallOutcome<'_>) {
        println!("{} {} {} ms", self.operation_id, outcome.status_code, outcome.duration.num_milliseconds());
    }
}

fn timed_client() -> Result<Client, ConfigurationException> {
    let client = Client::with_token(Some("https://api.example.com"), Some("token"), None)?
        .with_call_hook(Arc::new(Timing));
    Ok(client)
}
```

`start(info, headers)` runs after the headers are final (defaults, operation headers, per-call headers, authentication, cookies and the propagated trace context), so it can read and replace any of them; reuse the spelling a header already has. A header it sets is on every send of the call. `info` carries `operation_id` (as written in the spec), `method`, `url_template`, `url` (without query string and fragment), `server_address`, `clock` (the clock the client was built with), `tags`, `summary`, `deprecated`, `security` and `extensions`. It returns the observer to call when the call ends, or `None`. `finish(outcome)` runs exactly once on every way the call can end, with `status_code` (`0` when no response arrived), the lower-cased response `headers` (`None` when no response arrived), the `error` the caller receives (`None` on success) and `duration`, the time on the client's clock from right after `start` returns to the moment the outcome is known, before `finish` runs (zero when a hook refused the call before it starts) and `request_body_size`; a call whose future is dropped finishes with `CallCancelled`. An error thrown by `start` (a panic) reaches the caller unchanged, nothing is sent and `finish` is not called; an error thrown by `finish` is swallowed. The hook never changes the result or the error of the call. Combine several hooks with `call_hook::chain(vec![first, second])`: they start in the order given and finish in the reverse order. Set a hook with `Client::with_call_hook` or `ConfigurationBuilder::call_hook`.

`OpenTelemetryCallHook` is the hook that records one span, one request count and one duration histogram per call with the OpenTelemetry API. Enable the `opentelemetry` feature (the SDK itself does not need the OpenTelemetry SDK), then pass `OpenTelemetryCallHook::new()` for the global providers or `OpenTelemetryCallHook::with_providers(&tracer_provider, &meter_provider)` for your own.

```rust file
use std::sync::Arc;
use zitadel-client::Client;
use zitadel-client::ConfigurationException;

fn traced_client() -> Result<Client, ConfigurationException> {
    let client = Client::with_token(Some("https://api.example.com"), Some("token"), None)?
        .with_call_hook(Arc::new(zitadel-client::OpenTelemetryCallHook::new()));
    Ok(client)
}
```

The span is named with the operation id, has kind client and carries `http.request.method`, `url.template`, `server.address`, `http.response.status_code` (only when a response arrived) and `error.type` (only on failure: the status code for a status of 400 or more, otherwise `timeout`, `network_error`, `serialization_error`, `cancelled` or `_OTHER`). The counter `http.client.request.count` (unit `{request}`) and the histogram `http.client.request.duration` (unit `s`) carry the same attributes; the histogram's own count equals the request count. The instrumentation scope is the published package name and the SDK version. The hook writes `traceparent` itself, so it names the client span as its parent. No attribute carries a query string, a header value or a credential.

#### Retry notifications

The observer a hook returns can also take a retry notification. It is called before each wait with the number of the attempt that failed, the wait, the status code (0 when no response arrived) and the error. The number of attempts of a call is one more than the number of notifications. In Rust it is the method `retry(info)` of `CallObserver`, which does nothing unless you write it; `info` is a `RetryInfo` with `attempt`, `delay`, `status_code` and `error`.

### Operation metadata

Every operation carries what the specification says about it: the operation id, the HTTP method, the path template, the tags, the summary, the deprecated flag, the security requirements (the schemes and scopes of each alternative) and the vendor extensions (`x-...`), each value as JSON text.

- **Call hook.** The call information that a hook is told holds these values: `operation_id`, `method`, `url_template`, `tags`, `summary`, `deprecated`, `security` and `extensions`.
- **Documentation.** The documentation comment of every operation method shows its tags, deprecation, security and extensions.
- **Annotation.** Rust cannot carry an annotation on a method, so the metadata is in the call information and the documentation only.

To refuse the calls of operations with a tag such as `unsafe`, add a hook that panics when the call starts. Nothing is sent, and the panic reaches the caller.

```rust file
use std::collections::HashMap;
use std::sync::Arc;
use zitadel-client::{CallHook, CallInfo, CallObserver, ConfigurationException};
use zitadel-client::Client;

struct RefuseUnsafe;

impl CallHook for RefuseUnsafe {
    fn start(&self, info: &CallInfo, _headers: &mut HashMap<String, String>) -> Option<Box<dyn CallObserver>> {
        assert!(!info.tags.contains(&"unsafe"), "{} is tagged unsafe", info.operation_id);
        None
    }
}

fn refusing_client() -> Result<Client, ConfigurationException> {
    let client = Client::with_token(Some("https://api.example.com"), Some("token"), None)?
        .with_call_hook(Arc::new(RefuseUnsafe));
    Ok(client)
}
```

### Operations and OAuth scopes

Each operation is listed with the OAuth scopes its security requirement declares. An operation whose accepted schemes name no scope lists none, and sends the scopes the authenticator is configured with.

`REFERENCE.md` has an example of every operation.

| Operation | Method and path | OAuth scopes |
| --- | --- | --- |
| `get_application` | `GET /projects/{project_id}/applications/{application_id}` | `application.read` of `oauth2` |
| `get_application_revision` | `GET /projects/{project_id}/applications/revisions/{revision_id}` | `application.read` of `oauth2` |
| `publish_application` | `POST /projects/{project_id}/applications` | `application.write` of `oauth2` |
| `query_applications` | `POST /projects/{project_id}/applications/query` | `application.read` of `oauth2` |
| `rotate_application_client_secret` | `POST /projects/{project_id}/applications/{application_id}/client_secret/rotate` | `application.write` of `oauth2` |
| `create_auth_attempt` | `POST /projects/{project_id}/auth_attempts` | `auth_attempt.write` of `oauth2` |
| `create_auth_attempt_challenge` | `POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges` | `auth_attempt.write` of `oauth2` |
| `create_auth_attempt_handoff` | `POST /projects/{project_id}/auth_attempts/{attempt_id}/handoff` | `auth_attempt.write` of `oauth2` |
| `get_auth_attempt` | `GET /projects/{project_id}/auth_attempts/{attempt_id}` | `auth_attempt.read` of `oauth2` |
| `verify_auth_attempt_challenge` | `POST /projects/{project_id}/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify` | `auth_attempt.write` of `oauth2` |
| `get_branding` | `GET /projects/{project_id}/branding/{branding_id}` | `branding.read` of `oauth2` |
| `list_branding` | `GET /projects/{project_id}/branding` | `branding.read` of `oauth2` |
| `publish_branding` | `POST /projects/{project_id}/branding` | `branding.write` of `oauth2` |
| `get_connection` | `GET /projects/{project_id}/connections/{connection_id}` | `connection.read` of `oauth2` |
| `get_connection_revision` | `GET /projects/{project_id}/connections/revisions/{revision_id}` | `connection.read` of `oauth2` |
| `list_connection_revisions` | `GET /projects/{project_id}/connections/{connection_id}/revisions` | `connection.read` of `oauth2` |
| `publish_connection` | `POST /projects/{project_id}/connections` | `connection.write` of `oauth2` |
| `query_connections` | `POST /projects/{project_id}/connections/query` | `connection.read` of `oauth2` |
| `get_delegation` | `GET /projects/{project_id}/delegations/{delegation_id}` | `delegation.read` of `oauth2` |
| `query_delegations` | `POST /projects/{project_id}/delegations/query` | `delegation.read` of `oauth2` |
| `revoke_delegation` | `POST /projects/{project_id}/delegations/{delegation_id}/revoke` | `delegation.delete` of `oauth2` |
| `create_deployment` | `POST /projects/{project_id}/deployments` | `deployment.write` of `oauth2` |
| `get_deployment` | `GET /projects/{project_id}/deployments/{deployment_id}` | `deployment.read` of `oauth2` |
| `list_deployment_variables` | `GET /projects/{project_id}/deployments/{deployment_id}/variables` | `deployment.read`, `variable.read` of `oauth2` |
| `list_deployments` | `GET /projects/{project_id}/deployments` | `deployment.read` of `oauth2` |
| `rollback_deployment` | `POST /projects/{project_id}/deployments/{deployment_id}/rollback` | `deployment.write` of `oauth2` |
| `get_event` | `GET /projects/{project_id}/events/{event_id}` | `events.read` of `oauth2` |
| `list_events` | `GET /projects/{project_id}/events` | `events.read` of `oauth2` |
| `get_flow_definition` | `GET /projects/{project_id}/flow_definitions/{flow_definition_id}` | `flow_definition.read` of `oauth2` |
| `list_flow_definitions` | `GET /projects/{project_id}/flow_definitions` | `flow_definition.read` of `oauth2` |
| `publish_flow_definition` | `POST /projects/{project_id}/flow_definitions` | `flow_definition.write` of `oauth2` |
| `create_flow` | `POST /projects/{project_id}/flows` | none |
| `get_flow_step` | `GET /projects/{project_id}/flows/{flow_id}` | none |
| `submit_flow_step` | `POST /projects/{project_id}/flows/{flow_id}/submit` | none |
| `accept_invitation` | `POST /platform/invitations/accept` | `role_assignment.create` of `oauth2` |
| `cancel_invitation` | `DELETE /projects/{project_id}/invitations/{invitation_id}` | `role_assignment.delete` of `oauth2` |
| `create_invitation` | `POST /projects/{project_id}/invitations` | `role_assignment.create` of `oauth2` |
| `get_invitation` | `GET /projects/{project_id}/invitations/{invitation_id}` | `role_assignment.read` of `oauth2` |
| `list_invitations` | `GET /projects/{project_id}/invitations` | `role_assignment.read` of `oauth2` |
| `lookup_invitation` | `POST /platform/invitations/lookup` | `role_assignment.read` of `oauth2` |
| `reject_invitation` | `POST /platform/invitations/reject` | `role_assignment.create` of `oauth2` |
| `get_o_auth_settings` | `GET /projects/{project_id}/oauth_settings/{oauth_settings_id}` | `oauth_settings.read` of `oauth2` |
| `add_platform_origin` | `POST /platform/origins` | `origin.write` of `oauth2` |
| `build_platform_release` | `POST /platform/releases/build` | `release.write` of `oauth2` |
| `create_platform_admin` | `POST /platform/admins` | none |
| `create_platform_auth_attempt` | `POST /platform/auth_attempts` | `auth_attempt.write` of `oauth2` |
| `create_platform_auth_attempt_challenge` | `POST /platform/auth_attempts/{attempt_id}/challenges` | `auth_attempt.write` of `oauth2` |
| `create_platform_auth_attempt_handoff` | `POST /platform/auth_attempts/{attempt_id}/handoff` | `auth_attempt.write` of `oauth2` |
| `create_platform_deployment` | `POST /platform/deployments` | `deployment.write` of `oauth2` |
| `create_platform_flow` | `POST /platform/flows` | none |
| `create_platform_release` | `POST /platform/releases` | `release.write` of `oauth2` |
| `delete_platform_admin` | `DELETE /platform/admins/{user_id}` | none |
| `delete_platform_variable` | `DELETE /platform/variables/{variable_name}` | `variable.write` of `oauth2` |
| `evaluate_platform_policy` | `POST /platform/policies/evaluate` | `policy.read` of `oauth2` |
| `get_platform` | `GET /platform` | `project.write` of `oauth2` |
| `get_platform_application` | `GET /platform/applications/{application_id}` | `application.read` of `oauth2` |
| `get_platform_application_revision` | `GET /platform/applications/revisions/{revision_id}` | `application.read` of `oauth2` |
| `get_platform_auth_attempt` | `GET /platform/auth_attempts/{attempt_id}` | `auth_attempt.read` of `oauth2` |
| `get_platform_branding` | `GET /platform/branding/{branding_id}` | `branding.read` of `oauth2` |
| `get_platform_connection` | `GET /platform/connections/{connection_id}` | `connection.read` of `oauth2` |
| `get_platform_connection_revision` | `GET /platform/connections/revisions/{revision_id}` | `connection.read` of `oauth2` |
| `get_platform_delegation` | `GET /platform/delegations/{delegation_id}` | `delegation.read` of `oauth2` |
| `get_platform_deployment` | `GET /platform/deployments/{deployment_id}` | `deployment.read` of `oauth2` |
| `get_platform_event` | `GET /platform/events/{event_id}` | `events.read` of `oauth2` |
| `get_platform_flow_definition` | `GET /platform/flow_definitions/{flow_definition_id}` | `flow_definition.read` of `oauth2` |
| `get_platform_flow_step` | `GET /platform/flows/{flow_id}` | none |
| `get_platform_o_auth_settings` | `GET /platform/oauth_settings/{oauth_settings_id}` | `oauth_settings.read` of `oauth2` |
| `get_platform_policy` | `GET /platform/policies/{policy_id}` | `policy.read` of `oauth2` |
| `get_platform_policy_revision` | `GET /platform/policies/revisions/{revision_id}` | `policy.read` of `oauth2` |
| `get_platform_release` | `GET /platform/releases/{release_id}` | `release.read` of `oauth2` |
| `get_platform_schema` | `GET /platform/schemas/{schema_id}` | `schema.read` of `oauth2` |
| `get_platform_variable` | `GET /platform/variables/{variable_name}` | `variable.read` of `oauth2` |
| `list_platform_admins` | `GET /platform/admins` | `platform.read` of `oauth2` |
| `list_platform_branding` | `GET /platform/branding` | `branding.read` of `oauth2` |
| `list_platform_connection_revisions` | `GET /platform/connections/{connection_id}/revisions` | `connection.read` of `oauth2` |
| `list_platform_deployment_variables` | `GET /platform/deployments/{deployment_id}/variables` | `deployment.read`, `variable.read` of `oauth2` |
| `list_platform_deployments` | `GET /platform/deployments` | `deployment.read` of `oauth2` |
| `list_platform_events` | `GET /platform/events` | `events.read` of `oauth2` |
| `list_platform_flow_definitions` | `GET /platform/flow_definitions` | `flow_definition.read` of `oauth2` |
| `list_platform_policies` | `GET /platform/policies` | `policy.read` of `oauth2` |
| `list_platform_policy_revisions` | `GET /platform/policies/{policy_id}/revisions` | `policy.read` of `oauth2` |
| `list_platform_previews` | `GET /platform/previews` | `deployment.read` of `oauth2` |
| `list_platform_releases` | `GET /platform/releases` | `release.read` of `oauth2` |
| `list_platform_schemas` | `GET /platform/schemas` | `schema.read` of `oauth2` |
| `list_platform_variables` | `GET /platform/variables` | `variable.read` of `oauth2` |
| `publish_platform_application` | `POST /platform/applications` | `application.write` of `oauth2` |
| `publish_platform_branding` | `POST /platform/branding` | `branding.write` of `oauth2` |
| `publish_platform_connection` | `POST /platform/connections` | `connection.write` of `oauth2` |
| `publish_platform_flow_definition` | `POST /platform/flow_definitions` | `flow_definition.write` of `oauth2` |
| `publish_platform_policy` | `POST /platform/policies` | `policy.write` of `oauth2` |
| `publish_platform_schema` | `POST /platform/schemas` | `schema.write` of `oauth2` |
| `query_platform_applications` | `POST /platform/applications/query` | `application.read` of `oauth2` |
| `query_platform_connections` | `POST /platform/connections/query` | `connection.read` of `oauth2` |
| `query_platform_delegations` | `POST /platform/delegations/query` | `delegation.read` of `oauth2` |
| `remove_platform_origin` | `POST /platform/origins/remove` | `origin.delete` of `oauth2` |
| `remove_platform_preview` | `POST /platform/previews/remove` | `deployment.write` of `oauth2` |
| `revoke_platform_delegation` | `POST /platform/delegations/{delegation_id}/revoke` | `delegation.delete` of `oauth2` |
| `revoke_platform_release` | `POST /platform/releases/{release_id}/revoke` | `release.write` of `oauth2` |
| `rollback_platform_deployment` | `POST /platform/deployments/{deployment_id}/rollback` | `deployment.write` of `oauth2` |
| `rotate_platform_application_client_secret` | `POST /platform/applications/{application_id}/client_secret/rotate` | `application.write` of `oauth2` |
| `set_platform_variables` | `PATCH /platform/variables` | `variable.write` of `oauth2` |
| `submit_platform_flow_step` | `POST /platform/flows/{flow_id}/submit` | none |
| `update_platform` | `PATCH /platform` | `project.write` of `oauth2` |
| `verify_platform_auth_attempt_challenge` | `POST /platform/auth_attempts/{attempt_id}/challenges/{challenge_id}/verify` | `auth_attempt.write` of `oauth2` |
| `complete_my_platform_passkey_registration` | `POST /platform/users/me/passkeys/registrations/{registration_id}` | none |
| `complete_platform_user_passkey_registration` | `POST /platform/users/{user_id}/passkeys/registrations/{registration_id}` | `user.write` of `oauth2` |
| `create_my_platform_passkey_registration` | `POST /platform/users/me/passkeys/registrations` | none |
| `create_platform_session` | `POST /platform/sessions` | `session.write` of `oauth2` |
| `create_platform_team` | `POST /platform/teams` | `team.write` of `oauth2` |
| `create_platform_team_membership` | `POST /platform/teams/{team_id}/memberships` | `team_membership.create` of `oauth2` |
| `create_platform_user` | `POST /platform/users` | `user.write` of `oauth2` |
| `create_platform_user_passkey_registration` | `POST /platform/users/{user_id}/passkeys/registrations` | `user.write` of `oauth2` |
| `deactivate_platform_team` | `DELETE /platform/teams/{team_id}` | `team.delete` of `oauth2` |
| `delete_my_platform_identity_link` | `DELETE /platform/users/me/identity_links/{identity_link_id}` | none |
| `delete_my_platform_passkey` | `DELETE /platform/users/me/passkeys/{passkey_id}` | none |
| `delete_platform_team_membership` | `DELETE /platform/teams/{team_id}/memberships/{user_id}` | `team_membership.delete` of `oauth2` |
| `delete_platform_team_role` | `DELETE /platform/teams/{team_id}/memberships/{user_id}/role` | `team_membership.write` of `oauth2` |
| `delete_platform_user` | `DELETE /platform/users/{user_id}` | `user.delete` of `oauth2` |
| `delete_platform_user_passkey` | `DELETE /platform/users/{user_id}/passkeys/{passkey_id}` | `user.write` of `oauth2` |
| `exchange_platform_handoff` | `POST /platform/sessions/exchange` | `session.write` of `oauth2` |
| `get_my_platform_password_state` | `GET /platform/users/me/password` | `user.read` of `oauth2` |
| `get_my_platform_session` | `GET /platform/sessions/me` | none |
| `get_my_platform_session_csrf_token` | `GET /platform/sessions/me/csrf` | none |
| `get_my_platform_user` | `GET /platform/users/me` | `user.read` of `oauth2` |
| `get_my_platform_user_schema` | `GET /platform/users/me/schema` | `schema.read` of `oauth2` |
| `get_platform_session` | `GET /platform/sessions/{session_id}` | `session.read` of `oauth2` |
| `get_platform_team` | `GET /platform/teams/{team_id}` | `team.read` of `oauth2` |
| `get_platform_team_role` | `GET /platform/teams/{team_id}/memberships/{user_id}/role` | `team_membership.read` of `oauth2` |
| `get_platform_user` | `GET /platform/users/{user_id}` | `user.read` of `oauth2` |
| `get_platform_user_password_state` | `GET /platform/users/{user_id}/password` | `user.read` of `oauth2` |
| `list_my_platform_consents` | `GET /platform/users/me/consents` | `user.read` of `oauth2` |
| `list_my_platform_identity_links` | `GET /platform/users/me/identity_links` | `user.read` of `oauth2` |
| `list_my_platform_passkeys` | `GET /platform/users/me/passkeys` | `user.read` of `oauth2` |
| `list_my_platform_sessions` | `GET /platform/users/me/sessions` | `session.read` of `oauth2` |
| `list_my_platform_teams` | `GET /platform/users/me/teams` | `team.read` of `oauth2` |
| `list_platform_user_identity_links` | `GET /platform/users/{user_id}/identity_links` | `user.read` of `oauth2` |
| `list_platform_user_passkeys` | `GET /platform/users/{user_id}/passkeys` | `user.read` of `oauth2` |
| `list_platform_user_teams` | `GET /platform/users/{user_id}/teams` | `user.read`, `team_membership.read` of `oauth2` |
| `query_platform_sessions` | `POST /platform/sessions/query` | `session.read` of `oauth2` |
| `query_platform_teams` | `POST /platform/teams/query` | `team.read` of `oauth2` |
| `query_platform_users` | `POST /platform/users/query` | `user.read` of `oauth2` |
| `revoke_my_platform_consent` | `DELETE /platform/users/me/consents/{consent_id}` | none |
| `revoke_my_platform_consents` | `DELETE /platform/users/me/consents` | none |
| `revoke_my_platform_session` | `DELETE /platform/sessions/me` | none |
| `revoke_platform_session` | `DELETE /platform/sessions/{session_id}` | `session.delete` of `oauth2` |
| `revoke_platform_user_consents` | `DELETE /platform/users/{user_id}/consents` | `user.write` of `oauth2` |
| `set_platform_team_role` | `PUT /platform/teams/{team_id}/memberships/{user_id}/role` | `team_membership.write` of `oauth2` |
| `set_platform_user_password` | `PUT /platform/users/{user_id}/password` | `user.set_password` of `oauth2` |
| `update_my_platform_passkey` | `PATCH /platform/users/me/passkeys/{passkey_id}` | none |
| `update_my_platform_user` | `PATCH /platform/users/me` | `user.write` of `oauth2` |
| `update_platform_team` | `PATCH /platform/teams/{team_id}` | `team.write` of `oauth2` |
| `update_platform_user` | `PATCH /platform/users/{user_id}` | `user.write` of `oauth2` |
| `evaluate_policy` | `POST /projects/{project_id}/policies/evaluate` | `policy.read` of `oauth2` |
| `get_policy` | `GET /projects/{project_id}/policies/{policy_id}` | `policy.read` of `oauth2` |
| `get_policy_revision` | `GET /projects/{project_id}/policies/revisions/{revision_id}` | `policy.read` of `oauth2` |
| `list_policies` | `GET /projects/{project_id}/policies` | `policy.read` of `oauth2` |
| `list_policy_revisions` | `GET /projects/{project_id}/policies/{policy_id}/revisions` | `policy.read` of `oauth2` |
| `publish_policy` | `POST /projects/{project_id}/policies` | `policy.write` of `oauth2` |
| `list_project_previews` | `GET /projects/{project_id}/previews` | `deployment.read` of `oauth2` |
| `remove_project_preview` | `POST /projects/{project_id}/previews/remove` | `deployment.write` of `oauth2` |
| `add_project_origin` | `POST /projects/{project_id}/origins` | `origin.write` of `oauth2` |
| `complete_project_claim` | `POST /projects/{project_id}/claim/complete` | none |
| `create_project` | `POST /projects` | `project.write` of `oauth2` |
| `create_project_claim` | `POST /projects/{project_id}/claim/init` | `project.write` of `oauth2` |
| `get_project` | `GET /projects/{project_id}` | `project.write` of `oauth2` |
| `get_project_claim_status` | `GET /projects/{project_id}/claim/status` | `project.write` of `oauth2` |
| `get_project_claim_window` | `GET /projects/{project_id}/claim/window` | none |
| `list_my_projects` | `GET /platform/users/me/projects` | `project.read` of `oauth2` |
| `list_project_members` | `GET /projects/{project_id}/members` | `project.write` of `oauth2` |
| `query_projects` | `POST /projects/query` | `project.write` of `oauth2` |
| `remove_project_origin` | `POST /projects/{project_id}/origins/remove` | `origin.delete` of `oauth2` |
| `update_project` | `PATCH /projects/{project_id}` | `project.write` of `oauth2` |
| `build_release` | `POST /projects/{project_id}/releases/build` | `release.write` of `oauth2` |
| `create_release` | `POST /projects/{project_id}/releases` | `release.write` of `oauth2` |
| `get_release` | `GET /projects/{project_id}/releases/{release_id}` | `release.read` of `oauth2` |
| `list_releases` | `GET /projects/{project_id}/releases` | `release.read` of `oauth2` |
| `revoke_release` | `POST /projects/{project_id}/releases/{release_id}/revoke` | `release.write` of `oauth2` |
| `create_role_assignment` | `POST /projects/{project_id}/role_assignments` | `role_assignment.create` of `oauth2` |
| `delete_role_assignment` | `DELETE /projects/{project_id}/role_assignments/{role_assignment_id}` | `role_assignment.delete` of `oauth2` |
| `get_role_assignment` | `GET /projects/{project_id}/role_assignments/{role_assignment_id}` | `role_assignment.read` of `oauth2` |
| `query_role_assignments` | `POST /projects/{project_id}/role_assignments/query` | `role_assignment.read` of `oauth2` |
| `get_schema` | `GET /projects/{project_id}/schemas/{schema_id}` | `schema.read` of `oauth2` |
| `list_schemas` | `GET /projects/{project_id}/schemas` | `schema.read` of `oauth2` |
| `publish_schema` | `POST /projects/{project_id}/schemas` | `schema.write` of `oauth2` |
| `search` | `POST /platform/search` | `project.write` of `oauth2` |
| `create_session` | `POST /projects/{project_id}/sessions` | `session.write` of `oauth2` |
| `exchange_handoff` | `POST /projects/{project_id}/sessions/exchange` | `session.write` of `oauth2` |
| `get_my_session` | `GET /projects/{project_id}/sessions/me` | none |
| `get_my_session_csrf_token` | `GET /projects/{project_id}/sessions/me/csrf` | none |
| `get_session` | `GET /projects/{project_id}/sessions/{session_id}` | `session.read` of `oauth2` |
| `query_sessions` | `POST /projects/{project_id}/sessions/query` | `session.read` of `oauth2` |
| `revoke_my_session` | `DELETE /projects/{project_id}/sessions/me` | none |
| `revoke_session` | `DELETE /projects/{project_id}/sessions/{session_id}` | `session.delete` of `oauth2` |
| `create_sign_in` | `POST /projects/{project_id}/sign_ins` | `auth_attempt.write` of `oauth2` |
| `create_sign_up` | `POST /projects/{project_id}/sign_ups` | `auth_attempt.write` of `oauth2` |
| `verify_sign_in` | `POST /projects/{project_id}/sign_ins/{attempt_id}/verify` | `auth_attempt.write` of `oauth2` |
| `get_live` | `GET /livez` | none |
| `get_ready` | `GET /readyz` | none |
| `create_team` | `POST /projects/{project_id}/teams` | `team.write` of `oauth2` |
| `create_team_membership` | `POST /projects/{project_id}/teams/{team_id}/memberships` | `team_membership.create` of `oauth2` |
| `deactivate_team` | `DELETE /projects/{project_id}/teams/{team_id}` | `team.delete` of `oauth2` |
| `delete_team_membership` | `DELETE /projects/{project_id}/teams/{team_id}/memberships/{user_id}` | `team_membership.delete` of `oauth2` |
| `get_team` | `GET /projects/{project_id}/teams/{team_id}` | `team.read` of `oauth2` |
| `query_teams` | `POST /projects/{project_id}/teams/query` | `team.read` of `oauth2` |
| `update_team` | `PATCH /projects/{project_id}/teams/{team_id}` | `team.write` of `oauth2` |
| `complete_my_passkey_registration` | `POST /projects/{project_id}/users/me/passkeys/registrations/{registration_id}` | none |
| `complete_user_passkey_registration` | `POST /projects/{project_id}/users/{user_id}/passkeys/registrations/{registration_id}` | `user.write` of `oauth2` |
| `create_my_passkey_registration` | `POST /projects/{project_id}/users/me/passkeys/registrations` | none |
| `create_my_personal_access_token` | `POST /platform/users/me/personal_access_tokens` | `personal_access_token.create` of `oauth2` |
| `create_user` | `POST /projects/{project_id}/users` | `user.write` of `oauth2` |
| `create_user_passkey_registration` | `POST /projects/{project_id}/users/{user_id}/passkeys/registrations` | `user.write` of `oauth2` |
| `delete_my_identity_link` | `DELETE /projects/{project_id}/users/me/identity_links/{identity_link_id}` | none |
| `delete_my_passkey` | `DELETE /projects/{project_id}/users/me/passkeys/{passkey_id}` | none |
| `delete_user` | `DELETE /projects/{project_id}/users/{user_id}` | `user.delete` of `oauth2` |
| `delete_user_passkey` | `DELETE /projects/{project_id}/users/{user_id}/passkeys/{passkey_id}` | `user.write` of `oauth2` |
| `get_my_password_state` | `GET /projects/{project_id}/users/me/password` | `user.read` of `oauth2` |
| `get_my_user` | `GET /projects/{project_id}/users/me` | `user.read` of `oauth2` |
| `get_my_user_schema` | `GET /projects/{project_id}/users/me/schema` | `schema.read` of `oauth2` |
| `get_user` | `GET /projects/{project_id}/users/{user_id}` | `user.read` of `oauth2` |
| `get_user_password_state` | `GET /projects/{project_id}/users/{user_id}/password` | `user.read` of `oauth2` |
| `list_my_consents` | `GET /projects/{project_id}/users/me/consents` | `user.read` of `oauth2` |
| `list_my_identity_links` | `GET /projects/{project_id}/users/me/identity_links` | `user.read` of `oauth2` |
| `list_my_passkeys` | `GET /projects/{project_id}/users/me/passkeys` | `user.read` of `oauth2` |
| `list_my_personal_access_tokens` | `GET /platform/users/me/personal_access_tokens` | `personal_access_token.read` of `oauth2` |
| `list_my_sessions` | `GET /projects/{project_id}/users/me/sessions` | `session.read` of `oauth2` |
| `list_my_teams` | `GET /projects/{project_id}/users/me/teams` | `team.read` of `oauth2` |
| `list_user_identity_links` | `GET /projects/{project_id}/users/{user_id}/identity_links` | `user.read` of `oauth2` |
| `list_user_passkeys` | `GET /projects/{project_id}/users/{user_id}/passkeys` | `user.read` of `oauth2` |
| `list_user_teams` | `GET /projects/{project_id}/users/{user_id}/teams` | `user.read`, `team_membership.read` of `oauth2` |
| `query_users` | `POST /projects/{project_id}/users/query` | `user.read` of `oauth2` |
| `revoke_my_consent` | `DELETE /projects/{project_id}/users/me/consents/{consent_id}` | none |
| `revoke_my_consents` | `DELETE /projects/{project_id}/users/me/consents` | none |
| `revoke_my_personal_access_token` | `DELETE /platform/users/me/personal_access_tokens/{personal_access_token_id}` | `personal_access_token.delete` of `oauth2` |
| `revoke_user_consents` | `DELETE /projects/{project_id}/users/{user_id}/consents` | `user.write` of `oauth2` |
| `set_user_password` | `PUT /projects/{project_id}/users/{user_id}/password` | `user.set_password` of `oauth2` |
| `update_my_passkey` | `PATCH /projects/{project_id}/users/me/passkeys/{passkey_id}` | none |
| `update_my_user` | `PATCH /projects/{project_id}/users/me` | `user.write` of `oauth2` |
| `update_user` | `PATCH /projects/{project_id}/users/{user_id}` | `user.write` of `oauth2` |
| `delete_variable` | `DELETE /projects/{project_id}/variables/{variable_name}` | `variable.write` of `oauth2` |
| `get_variable` | `GET /projects/{project_id}/variables/{variable_name}` | `variable.read` of `oauth2` |
| `list_variables` | `GET /projects/{project_id}/variables` | `variable.read` of `oauth2` |
| `set_variables` | `PATCH /projects/{project_id}/variables` | `variable.write` of `oauth2` |

### Security schemes

- `sessionCookie`: The session cookie issued at session creation or superseding handoff exchange. A browser holds it as `__Host-zitadel_session`, with `Secure`. Over plain http to a loopback host (`localhost`, `127.0.0.1`, `::1`) the server sets it as `zitadel_session` instead, without `Secure` or the prefix, so that Safari keeps it, and accepts that name there too; `__Host-zitadel_session` takes precedence. A program sends `__Host-zitadel_session` over any transport. A missing or invalid cookie yields `401` with code `auth.unauthorized` and the message `Missing or invalid session token.` Cross-site request forgery (CSRF) protection: a state-changing request that this cookie authenticates must come from the same origin. A cross-site browser request is refused with `403` and code `auth.csrf_invalid`. Every such request must also send the session's token from `GET /sessions/me/csrf` in the `X-Zitadel-CSRF` header, or it answers the same `403`. The only exceptions are the `POST …/query` reads and `POST /invitations/lookup`, which need no token. Safe methods (`GET`) are not checked. A request a project secret authenticates is not affected.

### Credentials

`Client::with_token(host, access_token, transport_options)` takes both
values as `Option<&str>`. The value you pass wins; when you pass `None` the
client reads the environment variable once, while it is built:
`ZITADEL_NEXT_GEN_BASE_URL` for the host and `ZITADEL_NEXT_GEN_TOKEN` for the token. An
empty variable counts as unset. A value that is neither passed nor set fails
the constructor with `ConfigurationException::InvalidArgument`, so a missing
credential never surfaces on the first request.

To renew a token without rebuilding the client, pass a callback instead:
`Client::with_token_provider(host, provider, transport_options)` takes an
`Arc<dyn Fn() -> Result<String, Box<dyn std::error::Error + Send + Sync>> + Send + Sync>`
(`TokenProvider`) that is called for every request, and `ZITADEL_NEXT_GEN_TOKEN`
is not read. An error the provider returns fails that request with that same
error.

The authenticator written for each security scheme in the API does the same for
its own credentials. Every credential is an `Option<&str>` argument: the value
you pass wins, even an empty one (the underlying authenticator then rejects it);
when you pass `None` the variable below is read once, while the authenticator
is built, and an empty variable counts as unset. A credential that is neither
passed nor set fails `new` with `ConfigurationException::InvalidArgument` naming the
variable, so the failure comes before the client exists. A Bearer scheme's
authenticator also has `with_token_provider(host, provider)`, which takes the
token from a callback instead and reads no variable.

| Scheme | Field | Environment variable |
|---|---|---|
| `oauth2` | `clientId` | `ZITADEL_NEXT_GEN_CLIENT_ID` |
| `oauth2` | `clientSecret` | `ZITADEL_NEXT_GEN_CLIENT_SECRET` |
| `oauth2` | `redirectUri` | `ZITADEL_NEXT_GEN_REDIRECT_URI` |
| `sessionCookie` | `apiKey` | `ZITADEL_NEXT_GEN_API_KEY` |

Set `envVarPrefix` when generating to change the `ZITADEL_NEXT_GEN` prefix.

### Credentials per security scheme

`Client::with_credentials` takes a `Credentials` with one optional authenticator for each security scheme of the API, in a field named after the scheme. Each operation uses the credential of the first scheme in its own security requirement that you configured, and there is no per-call override. The single authenticator, when there is one, serves an operation none of your scheme credentials matches. An operation that declares no security never sends a credential.

### Cookie parameters

A cookie parameter is sent exactly as you give it when every character is a legal RFC 6265 cookie-octet: printable ASCII except space, double quote, comma, semicolon and backslash. A value with any other character fails with `ConfigurationException::InvalidArgument` before any request is sent, so percent-encode such a value first. The SDK never encodes a cookie value for you.

### Errors

`ApiException` carries `request_method()` and `request_path()`, and so does the
`ApiErrorFields` of `ApiErrorKind`; the status wrappers (`NotFoundException`,
`ServerException`, `NetworkException`, ...) reach them through `api_error()`. The path
is the operation path without scheme, host, query string or fragment, so a
credential in a query string never reaches an error. The text names them on a `Request:` line after the status line, as in
`Request: GET /items/7`.

When a body fails to decode inside a nested value, the error text ends with the path of the property, such as `items[2].price`.

### Operations with several success responses

When an operation declares several 2xx responses with different schemas, it returns a union, and the body is decoded as the schema of the status code the server answered with, never by guessing from its shape. It is an enum with one variant for each schema, so read it with `match`. `match_with`, which every `oneOf` and `anyOf` union has, takes one closure per variant and returns the result of the one that holds, so a variant the document gains later is a compile error and not a missed case; an `anyOf` can be built with no variant, so its `match_with` returns a `Result`.

### Models

A model is a plain value: bind it without `mut` and it cannot change. Every
property has a consuming `with_<property>(value)` method that returns the
model with that one field replaced, so `model.clone().with_name("x".to_string())`
is a changed copy and the original stays as it was. An optional property takes
the inner type and stores `Some(value)`.

### Closing the client

`client.close()` closes the client, and closing it twice does nothing more. The client is marked closed at once, so a call that starts afterwards fails with `ConfigurationException::InvalidState`. A call already in flight finishes, retries included, and the connections the SDK created are released when the last one ends. Streams that are still open are cancelled. The SDK never closes a `reqwest::Client` you supplied.

### Response compression

Requests send `Accept-Encoding: gzip, deflate, br, zstd` unless you set that
header, and the response body is decoded from `gzip`, `deflate`, `br` or `zstd`
before it reaches you; `Content-Encoding: identity` passes through.

To decode an encoding the SDK has no codec for, register a decoder on the transport options: `TransportOptions::builder().content_decoder("zstd", |encoded| zstd::stream::decode_all(encoded))`. A decoder is a function from the encoded body bytes to the decoded bytes. On a buffered call the name is advertised in `Accept-Encoding` after the built-in codecs and a body sent with that encoding is decoded through your decoder, which replaces a built-in codec of the same name. A streamed call advertises only the built-in codecs. No codec library is bundled.

### Logging

The SDK logs nothing unless you add the logging hook: `client.with_call_hook(Arc::new(LoggingCallHook::new()))`. It is exported from the crate. It needs the `log` feature and writes to the global logger of the `log` crate, or to one of your own with `LoggingCallHook::with_logger(logger)`; the fields are key and value pairs.

A call then writes one debug record when it ends, with the fields `operation.name`, `http.request.method`, `server.address`, `url.template`, `http.response.status_code`, `http.client.request.duration` (seconds), `http.request.attempts` (one more than the retries; the replay after a `401` is not counted), `http.request.body.size` (bytes before compression; none for a streamed or multipart body), `http.response.body.size` (the `Content-Length`), `http.response.content_type`, `error.type`, `http.response.request_id` (the `x-request-id` the server sent) and `trace_id`; a field with no value is left out. Each retry writes one warn record before its wait, with the first four of those fields, the status, `trace_id`, `retry.reason` (`timeout`, `rate_limit`, `status` or `network_error`), `retry.attempt` and `retry.delay` (seconds). At trace level it also writes the names of the headers, never their values. The only header values in a record are the media type, the `Content-Length` and the `x-request-id` of the response. No record holds any other header value, a query string, a body, the URL that was sent or a credential, and a failure is not logged as an error, because you receive it.

A hook of your own reads the size of the request body from `outcome.request_body_size`. The fields that a span also has are named like the attributes of the OpenTelemetry hook. Put the logging hook after that one in `call_hook::chain`, and `trace_id` is the trace of the call. The SDK does not use the OpenTelemetry logs API: connect the `log` crate to OpenTelemetry in your application.

With the `opentelemetry` feature each request carries the W3C `traceparent` of the span that is current when you call the operation; to hand a span to a call, wrap the call in `.with_context(cx)` (`opentelemetry::trace::FutureExt`).

### Configuration and transport options

`Configuration` holds what belongs to the API (the base URL and the default headers) and `TransportOptions` holds how bytes travel (proxy, TLS, timeout, retries and redirects). They stay two objects on purpose: one transport can serve several APIs, and one API can be reached through different transports.

### Default query parameters

`client.with_default_query_params(params)` (or `Configuration::builder().default_query_params(params)`) sets query parameters once for every request, for example a tenant or an API version. A value is a string, a number, a boolean or a list of them, and a parameter the call sends itself under the same name wins. Like a default header it goes to every URL the client calls, and never to the OAuth2 token endpoint or the OpenID Connect discovery document.

### Versioning

The version of this package is `0.0.1`. It is the version the generator was given and is not derived from the API document, so raise it when you generate from a changed document. The package follows semantic versioning: the clients, the options, the models and the errors are its public API. The oldest supported runtime is under Requirements, and it moves up when that release reaches its end of life.

## Development

The package has a `Makefile` with a target for each step below.

### Build

```bash
cargo build
```

### Test

```bash
cargo test
```

### Format and lint

| Tool | Component | Invoke |
| --- | --- | --- |
| Formatter | `rustfmt` (`rustup component add rustfmt`) | `cargo fmt` (write) / `cargo fmt -- --check` (verify) |
| Linter and static analyser | `clippy` (`rustup component add clippy`) | `cargo clippy --all-targets --all-features -- -D warnings` |
| Dependency audit | `cargo-deny` (`cargo install --locked cargo-deny`) | `cargo deny check` |
| Edition migration | built in | `cargo fix --edition` |

```bash
cargo fmt -- --check
cargo clippy --all-targets --all-features -- -D warnings
```

### Dependency audit

```bash
cargo deny check
```

### Package

- Name: `zitadel-client`
- Version: `0.0.1`
- Edition: `2021`
- MSRV: `1.89`
- License: MIT

## Platform notes

**WebAssembly in the browser.** The SDK compiles for `wasm32-unknown-unknown`, where `reqwest` runs on the
browser's `fetch`. It is not run in a browser by any test, and the retry and
timeout code uses `std::time::Instant` and `tokio::time`, which do not work on
that target yet. In the browser `fetch` owns proxies, TLS roots, redirects and
content decoding, so a proxy, a custom CA certificate or `verify_ssl(false)` is
refused when the transport options are built, redirects are followed by the
browser, a request body is read into memory before it is sent, and opening a
file body fails. `wasm32-wasip1` is not supported.

## Caveats

### Decimal precision

`format: decimal` fields and parameters are `rust_decimal::Decimal`.
The digits are read from the JSON text, never through an `f64`, and
written back exactly: a `type: number` decimal as a bare JSON number in
plain notation, a `type: string` decimal as a JSON string that keeps
its scale (`"12.50"`). A value with more than 28 significant digits,
the most a `Decimal` holds, fails with `SerializationException` instead of
being rounded. Add `rust_decimal` to your own `Cargo.toml` to build
these values.

A `type: number` with no format, `format: float` and `format: double`
are IEEE-754 binary floats (`f64`, `f32`), so they cannot hold every
decimal fraction exactly: `0.1 + 0.2` is `0.30000000000000004`. Do not
use them for prices, balances, or other money-typed fields.

`format: int64` is unaffected — Rust's `i64` natively represents the
full 64-bit range without precision loss.

### Optional and nullable

A property that is optional and a property that is nullable are both an `Option<T>`, so a missing key and an explicit `null` read the same once decoded, and neither is written back. A property that is required and nullable must be present when decoding and is always written, as `null` when it has no value. A required nullable query parameter is kept the same way: when its value is `None` the key is still sent, with an empty value (`?key=`).

### Unknown enum values and discriminators

An enum value the document does not list, and a discriminator value that maps to no schema, fail loudly with `SerializationException` when a response is decoded. They are never replaced by a default or kept as a raw value, so generate the SDK again when the API adds a value.

### Response headers

Every line of a header the server repeats is kept as its own value, in the order received, and nothing is joined. Names match without regard to case. `get(name)` returns the first value and `get_all(name)` returns every value, so a `Set-Cookie` whose `Expires` contains a comma comes back intact.

### Schema constraints

The constraints `pattern`, `minLength`, `maxLength`, `minimum`, `maximum`,
`multipleOf`, `minItems` and `maxItems` are validated by the server. The
generated models do not enforce them: the Rust model layer is plain `serde`
structs, which check types and required keys but have no native support for
these keywords, so a value outside a constraint is sent as given and the
server rejects it. If you want fast-fail validation before the network round
trip, plug in a JSON Schema validator crate.

A `uniqueItems` array is held in a `HashSet` (a `Vec` when its members have no
hash) and written in a defined order, whatever order its members were added
in: strings in code point order and numbers in numeric order, so equal sets
always give the same bytes. Do not rely on the order of any other kind of
member.

Constraint validation can be turned on with the `validate_constraints` configuration option, which is off by default. The SDK then checks every request body against the `minLength`, `maxLength`, `pattern`, `minimum`, `maximum`, `exclusiveMinimum`, `exclusiveMaximum`, `multipleOf`, `minItems`, `maxItems`, `minProperties` and `maxProperties` keywords of its schema and of the models it holds before the request is sent, and refuses a body that breaks one with an argument error such as `Invalid request body: label must be at least 2 characters long`. Responses are never checked, and a pattern the regular expression engine cannot compile is not enforced.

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

`mutualTLS` security schemes produce no authenticator. Configure the client certificate on your own `reqwest::Client` and pass it as described under Custom HTTP client.

### Conditional-required validation (`dependentRequired` / `dependentSchemas`)

JSON Schema 2019-09 keywords for "if field X is present, field Y is
also required" are **not enforced** by this SDK. No mainstream
OpenAPI client codegen implements them. The server is the authoritative
validator; if you want client-side checking, plug in a JSON Schema
validator library for your language.

### SOCKS proxies

`TransportOptionsBuilder::proxy()` accepts only `http://` and `https://` URLs.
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
