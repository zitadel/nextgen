# Your own parts

You can replace the parts of the library with your own, through `ZitadelAuthBuilder`. To wrap a part, give `decorator` a function. It gets `ZitadelParts` after all settings. Each trait has a contract test in `testkit`. Run the contract in a `tokio` test.

A cache has `add_within_limit(key, life, &ZitadelQuota { owner, limit })`. It answers `Added`, `Present` or `OverLimit`. A shared store must remove expired keys of the owner, look for the key, count and add in one atomic step, for example in one script or one transaction. A key that is present answers `Present`, also at the limit. Never remove an unexpired key to make room.

| Trait | Contract |
| --- | --- |
| `ZitadelCache` | `test_cache` |
| `ZitadelLocker` | `test_locker` |
| `ZitadelCredential` | `test_credential` |
| `ZitadelSigner` | `test_signer` |
| `ZitadelDecrypter` | `test_decrypter` |
| `ZitadelUserSessionSource` | `test_session_source` |
| `ZitadelUserSessionStore` | `test_session_store` |
| `ZitadelSessionIndex` | `test_session_index` |
| `ZitadelTokenVerifier` | `test_token_verifier` |
| `ZitadelDecider` | `test_decider` |
| `ZitadelGuard` | `test_guard` |
| `ZitadelDialect` | `test_dialect` |
| `ZitadelTokenStore` | `test_token_store` |
| `ZitadelRegistration` | `test_registration` |

`testkit` also has contracts for authorize steps, grants, token sources, login hooks, logout receivers, proof senders and proof checkers.

For a part of your own that needs the same cache or time as the library, such as a replay guard, use `auth.cache()` and `auth.clock()`.
