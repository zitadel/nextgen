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

Further kits check the clock, session index, token source, grant, signer, decrypter, algorithm, credential, proof sender and checker, authorize step, login hook, logout receiver, guard, token store and client registration. Their classes are named after the part, such as `ZitadelSignerContract`.

`ZitadelHttp` (`http`) is the transport. It must not follow redirects. Implement `stream` to give the MCP client the standalone event stream of a server; without it, the client sees a server that has none.
