# Own implementations

A signature algorithm that is not built in, such as EdDSA, is an `IZitadelAlgorithm` and an `IZitadelSigner`: see [EdDSA](../README.md#eddsa).

Each part is an interface in `ZitadelAuthOptions`. `ZitadelContracts` gives the cases that an implementation must pass; run each one in your test framework.

```csharp
foreach (var contract in ZitadelContracts.Cache(() => new ZitadelMemoryCache()))
    await contract.RunAsync();
```

| Port | Contract |
| --- | --- |
| Cache, locker, clock | `Cache`, `Locker`, `Clock` |
| Sessions | `SessionSource`, `SessionStore`, `SessionIndex` |
| Tokens | `TokenSource`, `TokenVerifier`, `Grant` |
| Keys | `Signer`, `Decrypter`, `Algorithm` |
| Calls | `Credential`, `ProofSender`, `ProofChecker` |
| Login and logout | `AuthorizeStep`, `LoginHook`, `LogoutReceiver` |
| Access | `Decider`, `Guard`, `Dialect` |

A cache has `AddWithinLimitAsync(key, life, quota)`, with a `ZitadelQuota` of an owner and a limit. It answers `Added`, `Present` or `OverLimit`. A shared store must remove expired keys of the owner, look for the key, count and add in one atomic step, for example in one script or one transaction. A key that is present answers `Present`, also at the limit. Never remove an unexpired key to make room.

The MCP package has `ZitadelTokenStoreContract.Cases` and `ZitadelRegistrationContract.Cases`.
