# Testing

`ZitadelFakeIssuer` is an issuer in memory, given to the options as the transport. `ZitadelFakeUser` describes a caller, and `ZitadelFixedClock`, `ZitadelFixedRandom` and `ZitadelScriptedTransport` control the rest.

```csharp
var issuer = new ZitadelFakeIssuer();
var auth = new ZitadelAuth(issuer.Config(), issuer.Options());
var user = ZitadelFakeUser.Named("ada").WithRole(ZitadelRole.From("admin"));
var request = await user.RequestAsync(HttpMethod.Get, "/admin", issuer.Clock);
var token = await issuer.TokenAsync(user.Claims());
```
