# Your own implementations

Each replaceable part is an interface, given to `ZitadelAuthOptions.builder()`. Each has a contract kit in `com.zitadel.auth.testkit` that you run in your tests.

| Interface | Option | Contract |
| --- | --- | --- |
| `ZitadelCache` | `cache` | `ZitadelCacheContract.verify(cache)` |
| `ZitadelLocker` | `locker` | `ZitadelLockerContract` |
| `ZitadelUserSessionSource`, `ZitadelUserSessionStore` | `sessionSource` | `ZitadelUserSessionSourceContract`, `ZitadelUserSessionStoreContract` |
| `ZitadelDecider` | `decider` | `ZitadelDeciderContract` |
| `ZitadelTokenVerifier` | `tokenVerifier` | `ZitadelTokenVerifierContract` |
| `ZitadelDialect` | `dialect` | `ZitadelDialectContract` |

`ZitadelHttp` (`http`) is the transport. It must not follow redirects.
