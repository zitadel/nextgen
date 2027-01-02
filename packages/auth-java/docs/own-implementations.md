# Own implementations

Each replaceable part is an interface, given to `ZitadelAuthOptions.builder()`. Each has a contract kit in `com.zitadel.auth.testkit` that you run in your tests.

| Interface | Option | Contract |
| --- | --- | --- |
| `ZitadelCache` | `cache` | `ZitadelCacheContract.verify(cache)` |
| `ZitadelLocker` | `locker` | `ZitadelLockerContract` |
| `ZitadelUserSessionSource`, `ZitadelUserSessionStore` | `sessionSource` | `ZitadelUserSessionSourceContract`, `ZitadelUserSessionStoreContract` |
| `ZitadelDecider` | `decider` | `ZitadelDeciderContract` |
| `ZitadelTokenVerifier` | `tokenVerifier` | `ZitadelTokenVerifierContract` |
| `ZitadelDialect` | `dialect` | `ZitadelDialectContract` |

Further kits check the clock, session index, token source, grant, signer, decrypter, algorithm, credential, proof sender and checker, authorize step, login hook, logout receiver, guard, token store and client registration. Their classes are named after the part, such as `ZitadelSignerContract`.

A cache has `addWithinLimit(key, lifeSeconds, quota)`, with a `ZitadelQuota` of an owner and a limit. It answers `ADDED`, `PRESENT` or `OVER_LIMIT`. A shared store must remove expired keys of the owner, look for the key, count and add in one atomic step, for example in one script or one transaction. A key that is present answers `PRESENT`, also at the limit. Never remove an unexpired key to make room.

`ZitadelHttpClient` (`http`) is the transport. It must not follow redirects. Implement `stream` to give the MCP client the standalone event stream of a server; without it, the client sees a server that has none.
