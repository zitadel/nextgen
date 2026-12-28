# Testing

`ZitadelFakeIssuer` is an issuer in memory, given to the options as the transport. `ZitadelFakeUser` describes a caller, and `ZitadelFixedClock`, `ZitadelFixedRandom` and `ZitadelScriptedTransport` control the rest.

```csharp
var issuer = new ZitadelFakeIssuer();
var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
var user = ZitadelFakeUser.Named("ada").WithRole(ZitadelRole.From("admin"));
var request = await user.RequestAsync(HttpMethod.Get, "/admin", issuer.Clock);
var token = await issuer.TokenAsync(user.Claims());
```

`issuer.LogIn(user)` sets the user of the next login. `issuer.Requests` lists the calls. `issuer.Answers` replaces an answer.

## The tests of this package

`dotnet test` runs the tests. The names of the test cases match the other libraries, and `packages/auth-testdata` holds the cases that all libraries share.
