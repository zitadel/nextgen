# Zitadel NextGen SDK - AI Agent Reference

## Installation

Add to your `Cargo.toml`:

```toml
[dependencies]
zitadel-client = "0.0.1"
```

## Quick Start

```rust statements
use zitadel-client::Client;

let host = std::env::var("ZITADEL_NEXT_GEN_BASE_URL")?;
let token = std::env::var("ZITADEL_NEXT_GEN_TOKEN")?;
let client = Client::with_token(Some(&host), Some(&token), None)?;
let result = client.system.get_live(None).await;
client.close();
result?;
```

## Authentication

All authentication is handled via `Authenticator` implementations passed to the client constructor.

### Security schemes

- `sessionCookie`: The session cookie issued at session creation or superseding handoff exchange. A browser holds it as `__Host-zitadel_session`, with `Secure`. Over plain http to a loopback host (`localhost`, `127.0.0.1`, `::1`) the server sets it as `zitadel_session` instead, without `Secure` or the prefix, so that Safari keeps it, and accepts that name there too; `__Host-zitadel_session` takes precedence. A program sends `__Host-zitadel_session` over any transport. A missing or invalid cookie yields `401` with code `auth.unauthorized` and the message `Missing or invalid session token.` Cross-site request forgery (CSRF) protection: a state-changing request that this cookie authenticates must come from the same origin. A cross-site browser request is refused with `403` and code `auth.csrf_invalid`. Every such request must also send the session's token from `GET /sessions/me/csrf` in the `X-Zitadel-CSRF` header, or it answers the same `403`. The only exceptions are the `POST …/query` reads and `POST /invitations/lookup`, which need no token. Safe methods (`GET`) are not checked. A request a project secret authenticates is not affected.

### Bearer Token

```rust file
use zitadel-client::auth::BearerAuthenticator;
use zitadel-client::Client;
use zitadel-client::ConfigurationException;

fn new_client() -> Result<Client, ConfigurationException> {
    let authenticator = BearerAuthenticator::new("https://api.example.com", "your-token")?;
    Ok(Client::new(Box::new(authenticator), None))
}
```

`with_token(host, access_token, transport_options)` takes `Option<&str>` values: an argument wins, then `ZITADEL_NEXT_GEN_BASE_URL` and `ZITADEL_NEXT_GEN_TOKEN` are read once at construction (an empty variable is unset), and a value that is neither passed nor set fails with `ConfigurationException::InvalidArgument`. `with_token_provider(host, provider, transport_options)` takes an `Arc<dyn Fn() -> Result<String, Box<dyn std::error::Error + Send + Sync>> + Send + Sync>` that is called for every request; an error it returns fails that request with that same error.

### API Key

```rust file
use zitadel-client::auth::{ApiKeyAuthenticator, ApiKeyLocation};
use zitadel-client::Client;
use zitadel-client::ConfigurationException;

fn new_client() -> Result<Client, ConfigurationException> {
    let authenticator = ApiKeyAuthenticator::new("https://api.example.com", "key-name", "key-value", ApiKeyLocation::Header)?;
    Ok(Client::new(Box::new(authenticator), None))
}
```

### OAuth2 Client Credentials

```rust file
use zitadel-client::auth::oauth::OAuth2ClientCredentialsAuthenticator;
use zitadel-client::Client;

fn new_client() -> Client {
    let authenticator = OAuth2ClientCredentialsAuthenticator::new(
        "https://api.example.com", "client-id", "client-secret", "https://auth.example.com/token", vec![]);
    Client::new(Box::new(authenticator), None)
}
```

### OAuth2 Authorization Code

```rust file
use zitadel-client::auth::oauth::OAuth2AuthorizationCodeAuthenticator;
use zitadel-client::Client;

fn new_client() -> Client {
    let authenticator = OAuth2AuthorizationCodeAuthenticator::new(
        "https://api.example.com", "client-id", "client-secret",
        "https://auth.example.com/authorize", "https://auth.example.com/token",
        "https://app.example.com/callback", vec![], "");
    Client::new(Box::new(authenticator), None)
}
```

### Credentials per security scheme

`Client::with_credentials` takes a `Credentials` with one optional authenticator for each security scheme of the API, in a field named after the scheme. Each operation uses the credential of the first scheme in its own security requirement that you configured, and there is no per-call override. The single authenticator, when there is one, serves an operation none of your scheme credentials matches. An operation that declares no security never sends a credential.

### Credentials from the environment

The authenticator written for each security scheme takes every credential as an `Option<&str>`. The value you pass wins; with `None` the variable below is read once, when the authenticator is built (an empty variable is unset). A credential found in neither place fails `new` with `ConfigurationException::InvalidArgument` naming the variable, before the client exists. A Bearer scheme's authenticator also has `with_token_provider(host, provider)`, which reads no variable.

| Scheme | Field | Environment variable |
|---|---|---|
| `oauth2` | `clientId` | `ZITADEL_NEXT_GEN_CLIENT_ID` |
| `oauth2` | `clientSecret` | `ZITADEL_NEXT_GEN_CLIENT_SECRET` |
| `oauth2` | `redirectUri` | `ZITADEL_NEXT_GEN_REDIRECT_URI` |
| `sessionCookie` | `apiKey` | `ZITADEL_NEXT_GEN_API_KEY` |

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

An OAuth2 or OpenID Connect authenticator keeps its token in memory. To use it again in a later process, save the token that `set_token_listener` hands you after every grant and refresh, and give it to `restore_token` before the first call. `set_token_params` adds parameters such as `audience` to every token request. `revoke_token` ends the token at the revocation URL of the server (RFC 7009) and forgets it, for a sign-out. The URL is the argument of the call, or else the one set with `set_revocation_url`, which starts as the `x-revocation-url` of the security scheme; with neither, the call fails and nothing is sent. A refused revocation keeps the token, so the call can be repeated.

#### Client authentication method

OAuth2 clients can transmit their `client_id` and `client_secret` to the token endpoint two ways (RFC 6749 §2.3.1):

- `ClientAuthMethod::Body` (default) sends them as `application/x-www-form-urlencoded` parameters in the request body.
- `ClientAuthMethod::Basic` sends them as an HTTP Basic `Authorization` header.

Override the default if your authorization server only accepts one form:

```rust file
use zitadel-client::auth::oauth::{ClientAuthMethod, OAuth2ClientCredentialsAuthenticator};

fn new_authenticator() -> OAuth2ClientCredentialsAuthenticator {
    OAuth2ClientCredentialsAuthenticator::new(
        "https://api.example.com", "client-id", "client-secret", "https://auth.example.com/token", vec![])
        .with_client_auth_method(ClientAuthMethod::Basic)
}
```

## Servers

If the OpenAPI spec defines multiple servers, the generated `zitadel-client::servers` module exposes each as a `server_N()` function returning a `ServerConfiguration`, plus an `all_servers()` function returning a `Vec` of them. A server the spec gives a name is also found by that name with `servers::by_name("name")`, which fails with `ConfigurationException::InvalidArgument` when no server has the name. Pass the desired server's URL to the client:

```rust file
use std::collections::HashMap;

use zitadel-client::servers::server_0;
use zitadel-client::Client;
use zitadel-client::ConfigurationException;

fn new_client() -> Result<Client, ConfigurationException> {
    let url = server_0().url(&HashMap::new())?;
    Client::with_token(Some(&url), Some("your-token"), None)
}
```

## Testing

The `Authenticator` trait is the seam for tests: substitute a fake authenticator that returns a known header map, and assert your code calls the API the way you expect.

```rust file
use std::collections::HashMap;
use std::future::Future;
use std::pin::Pin;

use zitadel-client::auth::Authenticator;
use zitadel-client::Client;

struct FakeAuthenticator;

impl Authenticator for FakeAuthenticator {
    fn host(&self) -> &str { "https://api.example.com" }

    fn auth_headers<'a>(
        &'a self,
    ) -> Pin<Box<dyn Future<Output = HashMap<String, String>> + Send + 'a>> {
        Box::pin(async {
            HashMap::from([("Authorization".to_string(), "Bearer test-token".to_string())])
        })
    }
}

fn new_test_client() -> Client {
    Client::new(Box::new(FakeAuthenticator), None)
}
```

## Error Handling

`ApiException::request_method()` and `request_path()` (also on `ApiErrorFields`, and through `api_error()` on every status wrapper) name the request that failed, without its query string.

Every failure the SDK produces implements the `OpenAPIException` marker trait, so a `&dyn OpenAPIException` holds any of them. It has four direct kinds: `ApiException` (an HTTP response or a transport failure), `SerializationException` (a request or response body that cannot be encoded or decoded), `OAuth2ServerException` (the token endpoint answered with an error) and `OAuth2TokenException` (the token response was unusable). The last two surface from the first authenticated call, so they are siblings of `ApiException`, not subtypes of it. Caller mistakes (a bad argument, a closed client) are the separate `ConfigurationException`. The error hierarchy is:

- `OpenAPIException` (root marker trait)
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

Every operation returns `Result<T, zitadel-client::Error>`. `Error` is a `#[non_exhaustive]` enum with one variant per error above: `Error::NotFound` and the other named statuses, `Error::Client` and `Error::Server` for any other 4xx and 5xx, `Error::Api` for any other status, `Error::Network`, `Error::NetworkTimeout`, `Error::Serialization`, `Error::Configuration` and the OAuth2 errors, one variant per error schema the API declares, and `Error::Other` for anything else, so a `match` ends with a wildcard arm. It implements `std::error::Error`, so `?` works, and `api_error()` returns the `ApiException` of any HTTP failure.

```rust file
use zitadel-client::api::options::GetApplicationOptions;
use zitadel-client::Client;
use zitadel-client::Error;

async fn get_application_or_report(
    client: &Client,
    project_id: String,
    application_id: String,
    options: Option<&GetApplicationOptions>,
) {
    match client.applications.get_application(project_id, application_id, options).await {
        Ok(value) => println!("Found: {value:?}"),
        Err(Error::NotFound(e)) => println!("Not found: {e}"),
        Err(e) => match e.api_error().map(|api| api.status_code()) {
            Some(400..=499) => println!("Client error: {e}"),
            Some(500..=599) => println!("Server error: {e}"),
            _ => println!("Error: {e}"),
        },
    }
}
```

## Configuration

### Custom Transport Options

```rust file
use zitadel-client::auth::Authenticator;
use zitadel-client::Client;
use zitadel-client::{ConfigurationException, TransportOptions};

fn new_client(authenticator: Box<dyn Authenticator>) -> Result<Client, ConfigurationException> {
    let transport = TransportOptions::builder()
        .proxy("http://proxy:3128")
        .timeout(Some(5000))
        .build()?;

    Ok(Client::new(authenticator, Some(transport)))
}
```

### Retries

A call is retried up to `max_retries` times (default 2; `.max_retries(0)` disables it) after a network error before a response, and after a status of 408, 409, 429 or 500-599 except 501. The wait is 0.5 s doubling to 8 s with 25% jitter, or the `Retry-After` header (at most 60 s). Each retry is a fresh request with its authentication headers rebuilt, all inside the one `timeout`; a single-use `BodySource`, or a multipart body with a single-use file part, is never retried. `should_retry` in the per-call options is given each failed attempt and the decision of the SDK, and its answer decides for that call. An operation whose document sets `x-fern-retries` with `disabled: true` is sent once.

```rust file
use zitadel-client::{ConfigurationException, TransportOptions};

fn new_transport() -> Result<TransportOptions, ConfigurationException> {
    TransportOptions::builder().max_retries(0).build()
}
```

`TransportOptions::builder().idempotency_header("Idempotency-Key")` (off by default) adds one generated key to every call whose method is not GET, HEAD, OPTIONS or TRACE; every retry of the call sends the same value, and a key you send yourself is kept.

`TransportOptions::builder().clock(Arc::new(clock))` injects the clock the SDK reads time from and waits on: an `Arc<dyn Clock>` (by default `SystemClock`) that supplies the time for token expiry, `Retry-After` dates and call deadlines, and the waits for retries and reconnects. A test passes a clock it moves forward itself, so nothing waits in real time. `TransportOptions::builder().jitter(false)` turns off the random jitter on retry waits, which is on by default, so each wait is exactly the computed delay.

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

Pagination covers the token cursor, id cursor, offset, page number, `Link` header and next URL in the body styles. The override option and the vendor hints are as described in the readme.

### Custom HTTP client

```rust file
use std::error::Error;

use zitadel-client::auth::Authenticator;
use zitadel-client::Client;

fn new_client(authenticator: Box<dyn Authenticator>) -> Result<Client, Box<dyn Error + Send + Sync>> {
    let http = reqwest::Client::builder()
        .redirect(reqwest::redirect::Policy::none())
        .build()?;
    Ok(Client::with_http_client(authenticator, http, None)?)
}
```

The SDK sends every request through your `reqwest::Client` and never shuts it down. Combining it with `proxy`, `ca_cert_path` or `verify_ssl(false)` fails with `ConfigurationException::InvalidArgument`.

### Cancellation

Drop the future to cancel a call, or wrap it in `tokio::time::timeout` or `tokio::select!`. A `CancellationToken` set with `TransportOptionsBuilder::cancellation_token` cancels every call of the client (`RequestOptions::cancellation_token` sets one for a single transport request): the call fails with `CancelledException` ("The call was cancelled"). It covers a streamed body for its whole life: cancelling it while the body is open aborts the connection, and the next read raises the same error. `TransportOptions::timeout` bounds a call and fails with `NetworkTimeoutException`; cancellation is never reported as one.

### Per-call options

`client.with_default_query_params(params)` sets query parameters for every request; one the call sends itself wins.

Every operation takes `options: Option<&...Options>`, including one with no parameters and no security. Besides the operation's own optional parameters it carries `timeout(Duration)`, `max_retries(u32)`, `header(name, value)`, `omit_headers(&[&str])`, `raw_query(&str)`, `raw_body(Vec<(String, JsonValue)>)`, `request_url(&str)` and `should_retry(closure)` for that one call; they replace the client's timeout and retry budget and win over its default headers. `raw_query` appends query text after the encoded query parameters exactly as written, for a parameter the specification does not declare; it may hold only URL query characters and complete percent-encodings, and anything else is refused before the request is sent.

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

### Raw responses, timeouts and the request id

Every operation has a `..._with_http_info` variant that returns an `ApiResult` with the status code, the headers, the raw body and the decoded data; it is the way to read a response header. `timeout` on the transport options is one end-to-end budget in milliseconds for the whole call (default 60000), and a call that exceeds it fails with `NetworkTimeoutException`. `TransportOptions::builder().inject_request_id(true)` adds a unique `X-Request-ID` header to every request unless you set your own.

### Cookie parameters

A cookie parameter is sent exactly as you give it when every character is a legal RFC 6265 cookie-octet: printable ASCII except space, double quote, comma, semicolon and backslash. A value with any other character fails with `ConfigurationException::InvalidArgument` before any request is sent, so percent-encode such a value first. The SDK never encodes a cookie value for you.

### Closing the client

`client.close()` closes the client, and closing it twice does nothing more. The client is marked closed at once, so a call that starts afterwards fails with `ConfigurationException::InvalidState`. A call already in flight finishes, retries included, and the connections the SDK created are released when the last one ends. Streams that are still open are cancelled. The SDK never closes a `reqwest::Client` you supplied.

### Response compression, logging and versioning

A compressed response is decoded for you, and [README.md](README.md) lists the encodings. The SDK logs nothing unless you add the logging hook; the README shows how, and lists the fields it writes. The package follows semantic versioning.

### Hooks and telemetry

One optional hook runs around every call: `client.with_call_hook(Arc::new(hook))` (or `Configuration::builder().call_hook(hook)`). `CallHook::start(info, headers)` runs once per call after the headers are final and may edit them; it returns a `CallObserver` (or `None`) whose `finish(outcome)` runs exactly once with the status (`0` when no response arrived), the lower-cased headers (`None` when none arrived), the error and the `duration`, the time on the client's clock from right after `start` returns to the moment the outcome is known, before `finish` runs. `info` carries `clock`, the clock the client was built with. A panic in `start` reaches the caller; a panic in `finish` is swallowed. An observer that writes `retry(info)` is told of each retry before its wait with a `RetryInfo` (`attempt`, `delay`, `status_code`, `error`). `call_hook::chain(vec![a, b])` starts in order and finishes in reverse. `OpenTelemetryCallHook::new()` (feature `opentelemetry`) records one span, `http.client.request.count` and `http.client.request.duration` per call.

## API Methods

Each API group is exposed as a typed field on the client (e.g., `client.applications`). API classes have methods that correspond to OpenAPI operations, accepting typed request parameters and returning typed response models.

All API methods are asynchronous; call them with `.await`.

## Models

Models are generated as Rust structs in the `models` module.

```rust file
use zitadel-client::models::AddOriginResponse;

fn copy_of(model: &AddOriginResponse) -> AddOriginResponse {
    model.clone()
}
```

## Binary / File Uploads

A raw binary request body is a `BodySource` (see Streaming). Multipart file parameters are typed as `BodySource` (`Vec<BodySource>` for a multi-file field), the same type as a raw binary body, and are streamed (see Streaming). A binary response body is returned as a `ByteStream`, which is a `futures_core::Stream` of `Bytes` (see Streaming).

## Comment Style

Never place a comment on the same line as code. Use block comments (`/* ... */`); doc comments (`///`) are fine.

```good
/* This explains the logic */
let x = 1;
```

```bad
// This explains the logic
let x = 1;
```
