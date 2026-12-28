# Protect an API

```rust,ignore
let orders = auth
    .resource("https://orders.example.com".parse()?)
    .scopes(["orders:read".parse()?]);
let app = Router::new().route("/orders", get(list).route_layer(orders.guard().into_layer()));
```

The guard checks signed tokens locally with the keys of the server. It asks the server about opaque tokens. `.verifier(auth.remote_verifier())` asks the server about every token.

`.scopes(..)` and `.roles(..)` need every scope and every role that they name. A token in the query of a request gets 400. An `Authorization` header of another scheme, such as `Basic`, counts as no token.

`resource.document()` is the metadata of the API (RFC 9728). `.problem_details()` answers refusals with a JSON body (RFC 9457).

`.proof(checker)` also checks a signature of the request. See [stolen token protection](stolen-token-protection.md). A checker that refuses the token gives 401 and `invalid_token`. An outage of the login server or of the store of a checker gives 503.

To accept only tokens that a stolen copy cannot use, add a DPoP checker with `.proof(checker)`. See [stolen token protection](stolen-token-protection.md).

## Server metadata

The library keeps the server metadata for one hour, or for the `max-age` that the server names. If a refresh fails for a short time (no connection, time limit, status 429 or 5xx), it uses the old copy, for up to 24 hours after the last good fetch, and asks again after 30 seconds. An invalid answer, such as another issuer, is an error and drops the old copy.

## Signing keys during an outage

The signing keys of the server are cached, and stay in use while the server cannot be reached. They are used for at most 24 hours after the last successful fetch, so an outage of more than 24 hours refuses all tokens with `server_unavailable`.
