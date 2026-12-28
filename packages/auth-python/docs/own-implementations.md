# Own implementations

Each part that can change is a small protocol. Pass your implementation in `ZitadelAuthOptions`.

| Protocol | Option |
| --- | --- |
| `ZitadelCache` | `cache` |
| `ZitadelLocker` | `locker` |
| `ZitadelCredential` | `credential` |
| `ZitadelUserSessionSource` | `session_source` |
| `ZitadelLoginHook` | `login_hooks` |
| `ZitadelAuthorizeStep` | `authorize_steps` |
| `ZitadelDecider` | `decider` |
| `ZitadelTokenVerifier` | `token_verifier` |
| `ZitadelGuard` | `default_guard` |
| `Transport` | `transport` |

With more than one server, share the cache and the lock, for example in Redis. The contract kits check your implementation.

A cache has `add_within_limit(key, life_seconds, quota)`. It answers `added`, `present` or `over_limit`. A shared store must remove expired keys of the owner, look for the key, count and add in one atomic step, for example in one script or one transaction. A key that is present answers `present`, also at the limit. Never remove an unexpired key to make room.

## Traces and metrics

The library reports its operations through `zitadel_auth.telemetry.telemetry`. No span holds a token or an account name.

## Webhooks

`ZitadelWebhookVerifier` checks the signature and the time of a call from ZITADEL.

```python
verifier = ZitadelWebhookVerifier(signing_key, auth.services)
body = verifier.verify(request)
```

The verifier takes each call once, with a guard in the memory of the process. With several servers, pass `ZitadelWebhookOptions(replay=ZitadelReplayGuard(cache))` with a shared cache. `replay=False` turns the check off.
