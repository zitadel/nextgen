# Permission

Roles and scopes are decided from the token. Everything else needs a decider.

```csharp
var decider = new ZitadelAuthZenDecider(auth, "https://pdp.example.com");
var withDecider = new ZitadelAuth(auth.Config, new ZitadelAuthOptions { Decider = decider });
if (await auth.CanAsync(principal, ZitadelRole.From("admin"))) { }
var answer = await auth.DecideAsync(principal, ZitadelRole.From("admin")); // with the reason
```

`CanAllAsync` is true only if every object is allowed, and `DecideAllAsync` gives each answer. A denied answer or a decider error is 403; `server_unavailable` and `store_unavailable` are 503.

## Ask a policy service

`ZitadelAuthZenDecider` asks a service that speaks the OpenID AuthZEN Authorization API. It answers only an action on an object, and every answer of the service must hold a `decision`.
