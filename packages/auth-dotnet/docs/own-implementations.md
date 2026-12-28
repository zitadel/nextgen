# Own implementations

Each part is an interface in `ZitadelAuthOptions`. `ZitadelContracts` gives the cases that an implementation must pass; run each one in your test framework.

```csharp
foreach (var contract in ZitadelContracts.Cache(() => new ZitadelMemoryCache()))
    await contract.RunAsync();
```
