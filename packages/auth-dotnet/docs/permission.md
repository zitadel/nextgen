# Permission

Roles and scopes are decided from the token. Everything else needs a decider: a class of your own that implements `IZitadelDecider`, and that the auth object receives through `ZitadelAuthOptions.Decider`.

```csharp
var withDecider = new ZitadelAuth(auth.Config, new ZitadelAuthOptions { Decider = new OrderDecider() });
if (await auth.CanAsync(principal, ZitadelRole.From("admin"))) { }
var answer = await auth.DecideAsync(principal, ZitadelRole.From("admin")); // with the reason
```

`CanAllAsync` is true only if every object is allowed, and `DecideAllAsync` gives each answer. A denied answer or a decider error is 403; `server_unavailable` and `store_unavailable` are 503.

## Write a decider

`IZitadelDecider` has two members. `Answers` names the kinds of question the decider answers: `role`, `scope` or `action`. `DecideAsync` gets the questions of its kinds, and returns one `ZitadelAnswer` for each question, in the same order. A different number of answers is a server error, and a question of a kind that no decider answers is a configuration error.
