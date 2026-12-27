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

The guard accepts users only. Use `resource.WithCallers` to accept services. Use `resource.WithIntrospection` to ask Zitadel about every token. Opaque tokens always use introspection. The introspection answer must have `iss` and `exp`. A refresh token is refused.

The document at `/.well-known/oauth-protected-resource` follows RFC 9728.

To accept only tokens that a stolen copy cannot use, add a checker with `resource.WithProofs`. See `stolen-token-protection.md`.
