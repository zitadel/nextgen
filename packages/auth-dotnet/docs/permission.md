# Permission

Roles and scopes are decided from the token. Everything else needs a decider.

```csharp
var decider = new ZitadelAuthZenDecider(auth, "https://pdp.example.com");
var withDecider = new ZitadelAuth(auth.Config, new ZitadelAuthOptions { Decider = decider });
var answer = await auth.CanAsync(principal, ZitadelRole.From("admin"));
if (answer.Allowed) { }
```

`CanAllAsync` asks for several objects. A denied answer or a decider error is 403; `server_unavailable` and `store_unavailable` are 503.
