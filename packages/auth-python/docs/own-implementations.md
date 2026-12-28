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

## Traces and metrics

The library reports its operations through `zitadel_auth.telemetry.telemetry`. No span holds a token or an account name.

## Webhooks

`ZitadelWebhookVerifier` checks the signature and the time of a call from ZITADEL.

```python
verifier = ZitadelWebhookVerifier(signing_key, auth.services)
body = verifier.verify(request)
```

The verifier takes each call once, with a guard in the memory of the process. With several servers, pass `ZitadelWebhookOptions(replay=ZitadelReplayGuard(cache))` with a shared cache. `replay=False` turns the check off.
