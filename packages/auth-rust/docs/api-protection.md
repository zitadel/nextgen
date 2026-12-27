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

`.proof(checker)` also checks a signature of the request. See [stolen token protection](stolen-token-protection.md). A checker that cannot answer refuses the token with 401 and `invalid_token`, but an outage of the login server gives 503.
