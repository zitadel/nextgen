# API protection

An API accepts access tokens. The address of the API is the audience of its tokens.

```python
api = auth.resource("https://api.example.com", scopes=[ZitadelScope("orders:read")])
guard = api.guard()  # protects a route
metadata = api.document.to_response()  # /.well-known/oauth-protected-resource
```

The guard accepts users only. Use `callers=("user", "service")` to accept services. Use `verifier=ZitadelRemoteVerifier(auth.token_client)` to ask ZITADEL about every token. Opaque tokens always use introspection. The introspection answer must have `iss` and `exp`. A refresh token is refused.

The document follows RFC 9728.

To accept only tokens that a stolen copy cannot use, add a checker with `proofs=[...]`. See `stolen-token-protection.md`.

## Server metadata

The library keeps the server metadata for one hour. If a refresh fails for a short time (no connection, time limit, status 429 or 5xx), it uses the old copy, for up to seven days after the last good fetch, and asks again after 30 seconds. An invalid answer, such as another issuer, is an error and drops the old copy.
