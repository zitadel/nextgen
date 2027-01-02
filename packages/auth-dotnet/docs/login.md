# Login

A login is the authorization code flow with PKCE, a state and a nonce. An attempt is valid for 10 minutes and is used one time.

`/auth/login?return_to=/orders` starts one. Only a local path is accepted as `return_to`. To start it yourself:

```csharp
var redirect = await auth.Login.StartAsync(new ZitadelLoginStartOptions { ReturnTo = "/orders" }, request);
// redirect.Location and redirect.Cookies
```

`auth.Login.FinishAsync(request)` completes it at the redirect address. Add checks of your own with `LoginHooks`, and parameters with `AuthorizeSteps`; an own step cannot replace a security value.

`/auth/login?return_to=/orders&team=acme` returns to `/orders` and asks for the team `acme`. The library refuses an answer for another team. `?resource=https://api.example.com` asks for a token of that API (RFC 8707). The library also checks the issuer of the answer (RFC 9207).

## Run own rules after a login

A login hook can refuse or change a session: implement `IZitadelLoginHook`, throw `ZitadelAuthException` with `ZitadelErrorCode.LoginRefused` to refuse, and give it in `ZitadelAuthOptions.LoginHooks`.

## Log in from a command-line tool

The tool opens the browser and waits for the answer on a local port (RFC 8252). It fails with `try_again` after five minutes.

```csharp
var tokens = await new ZitadelLoopbackLogin(auth.Login).LoginAsync(address =>
{
    Console.WriteLine($"Open {address}");
    return Task.CompletedTask;
});
Console.WriteLine(tokens.ExpiresAt);
```
