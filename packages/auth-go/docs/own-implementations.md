# Own implementations

Each part that can change is a small interface. Pass your implementation to `auth.New` as an option.

| Interface | Option |
| --- | --- |
| `port.ZitadelCache` | `auth.WithCache` |
| `port.ZitadelLocker` | `auth.WithLocker` |
| `credential.ZitadelCredential` | `auth.WithCredential` |
| `session.ZitadelUserSessionSource` | `auth.WithSessionSource` |
| `login.ZitadelLoginHook` | `auth.WithLoginHooks` |
| `authorize.ZitadelAuthorizeStep` | `auth.WithAuthorizeSteps` |
| `permission.ZitadelDecider` | `auth.WithDecider` |
| `dialect.ZitadelTokenVerifier` | `auth.WithTokenVerifier` |
| `guard.ZitadelGuard` | `auth.WithDefaultGuard` |

With more than one server, share the cache and the lock, for example in Redis. The contract tests in `testkit` check your implementation.

A cache has `AddWithinLimit(ctx, key, life, port.ZitadelQuota{Owner, Limit})`. It answers `added`, `present` or `over_limit`. A shared store must remove expired keys of the owner, look for the key, count and add in one atomic step, for example in one script or one transaction. A key that is present answers `present`, also at the limit. Never remove an unexpired key to make room.

## Traces and metrics

The package `go.zitadel.com/auth/otelauth` sends spans and metrics to OpenTelemetry. No span holds a token or an account name.

```go
a, err := auth.New(cfg, otelauth.Instrument(nil, nil))
```

## Webhooks

`webhook.NewVerifier` checks the signature and the time of a call from Zitadel.

```go
verifier, err := webhook.NewVerifier(signingKey, time.Now)
if err != nil {
	return err
}
body, err := verifier.Verify(r)
```

The verifier takes each call once, with a guard in the memory of the process. With several servers, pass `webhook.WithReplayGuard` with a shared cache. `webhook.WithoutReplayGuard` turns the check off.
