# Login

A login is the authorization code flow with PKCE, a state and a nonce. An attempt is valid for 10 minutes and is used one time.

`/auth/login?return_to=/orders` starts one. Only a local path is accepted as `return_to`. To start it yourself:

```csharp
var redirect = await auth.Login.StartAsync(new ZitadelLoginStartOptions { ReturnTo = "/orders" }, request);
// redirect.Location and redirect.Cookies
```

`auth.Login.FinishAsync(request)` completes it at the redirect address. Add checks of your own with `LoginHooks`, and parameters with `AuthorizeSteps`; an own step cannot replace a security value.
