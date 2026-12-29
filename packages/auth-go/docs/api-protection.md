# API protection

An API accepts access tokens. The address of the API is the audience of its tokens.

```go
api, err := a.Resource("https://api.example.com", resource.WithScopes("orders:read"))
if err != nil {
	return err
}
mux.Handle("/.well-known/oauth-protected-resource", api.Document())
mux.Handle("/orders", guard.Middleware(api.Guard())(handler))
```

An API needs no client ID. Login, logout and calls to the token endpoint report `config_invalid` until one is set.

The guard accepts users only. Use `resource.WithCallers` to accept services. `resource.WithRoles` needs every role, in the active team of the caller. Use `resource.WithIntrospection` to ask Zitadel about every token. Opaque tokens always use introspection. The introspection answer must have `iss` and `exp`. A refresh token is refused.

The document at `/.well-known/oauth-protected-resource` follows RFC 9728.

To accept only tokens that a stolen copy cannot use, add a checker with `resource.WithProofs`. See `stolen-token-protection.md`.

## Server metadata

The library keeps the server metadata for one hour. If a refresh fails for a short time (no connection, time limit, status 429 or 5xx), it uses the old copy, for up to 24 hours after the last good fetch, and asks again after 30 seconds. An invalid answer, such as another issuer, is an error and drops the old copy.

## Signing keys during an outage

The signing keys of the server are cached, and stay in use while the server cannot be reached. They are used for at most 24 hours after the last successful fetch, so an outage of more than 24 hours refuses all tokens with `server_unavailable`.
