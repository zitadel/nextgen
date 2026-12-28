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

The MCP package has `ZitadelTokenStoreContract.Cases` and `ZitadelRegistrationContract.Cases`.
