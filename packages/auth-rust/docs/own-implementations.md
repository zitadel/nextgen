# Your own parts

You can replace the parts of the library with your own, through `ZitadelAuthBuilder`. Each trait has a contract test in `testkit`. Run the contract in a `tokio` test.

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
