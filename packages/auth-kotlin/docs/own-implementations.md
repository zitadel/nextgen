# Own implementations

Each replaceable part is an interface or a `fun interface`, given to `ZitadelAuthOptions.builder()`. Each has a contract object in `com.zitadel.auth.testkit` that you run in your tests.

| Interface | Option | Contract |
| --- | --- | --- |
| `ZitadelCache` | `cache` | `ZitadelCacheContract.verify(cache)` |
| `ZitadelLocker` | `locker` | `ZitadelLockerContract.verify(locker)` |
| `ZitadelUserSessionSource`, `ZitadelUserSessionStore` | `sessionSource` | `ZitadelUserSessionSourceContract.verify(source)`, `ZitadelUserSessionStoreContract.verify(store)` |
| `ZitadelDecider` | `decider` | `ZitadelDeciderContract.verify(decider, questions)` |
| `ZitadelTokenVerifier` | `tokenVerifier` | `ZitadelTokenVerifierContract.verify(verifier, token, want)` |
| `ZitadelDialect` | `dialect` | `ZitadelDialectContract.verify(dialect)` |
| `ZitadelGuard` | `defaultGuard` and the guards of your routes | `ZitadelGuardContract.verify(guard)` |

Further contracts check the clock, the session index, the token source, the grant, the signer, the decrypter, the algorithm, the credential, the proof sender and checker, the authorize step, the login hook, the logout receiver, the token store and the client registration. Their objects are named after the part, such as `ZitadelSignerContract`.

A cache has `addWithinLimit(key, lifeSeconds, quota)`, with a `ZitadelQuota` of an owner and a limit. It answers `ADDED`, `PRESENT` or `OVER_LIMIT`, as a `ZitadelAddOutcome`. A shared store must remove expired keys of the owner, look for the key, count and add in one atomic step, for example in one script or one transaction. A key that is present answers `PRESENT`, also at the limit. Never remove an unexpired key to make room.

`ZitadelHttp` is the transport. It must not follow redirects. `ZitadelMemoryCache` and `ZitadelMemoryLocker` are the in-memory defaults, and they serve one process only.
