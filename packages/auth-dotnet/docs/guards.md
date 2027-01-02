# Guards

A guard answers with proceed, redirect or refuse. `auth.Guards` has `Login`, `SignedOut`, `Reject`, `Role`, `Scope`, `Permission`, `StepUp` and `Actor`.

```csharp
app.MapGet("/admin", () => "ok")
    .RequireZitadel(auth.Guards.Role(ZitadelRole.From("admin")));
```

A role or scope guard with `Callers`, `Expectation` or `Proofs` in its `ZitadelRejectOptions` is an API guard, which refuses and never redirects. Without one of them it is a web guard. An option that a guard would not read is refused with `config_invalid`.

A write with a session cookie from another origin gets 403. A refusal has an empty body unless `ProblemDetails` is set. A temporary error gets 503 with `Retry-After: 5`.

A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.

| Guard | Proceeds when |
| --- | --- |
| `Login()` | the request has a session |
| `Reject(options)` | the request has a session or a token. It never redirects. With `Proofs`, it also checks them |
| `Role`, `Scope`, `Permission` | the caller holds the role, scope or action |
| `StepUp` | the login is strong or recent enough |
| `Actor()` | someone acts for the user |

A service token passes a guard only with `Callers = [ZitadelPrincipalKind.Service]` and an expectation.

A guard always runs the guards inside it, also after the session middleware. Only `ZitadelAllGuards` hands the caller of one guard to the next, so that a proof is checked once.

Guards that run after each other approve one caller. Every role, step-up and actor check runs on the caller that the chain returns. Two guards that find different callers refuse the request, inside `ZitadelAllGuards` and across stacked guards and middleware. `UseZitadel` refuses a session of another caller than an earlier step approved; a request with a token does not read its session at all.

## Ask for a stronger login

```csharp
var pay = auth.Guards.StepUp(new ZitadelAssurance(Mfa: true, MaxAgeSeconds: 300));
// For an API, name its guard. The caller then gets a challenge instead of a login page.
var payApi = auth.Guards.StepUp(new ZitadelAssurance(Mfa: true), auth.Guards.Reject());
```

A browser page load is sent to a new login. A page load is a GET or HEAD that accepts `text/html` and has no `Authorization` header. Any other request without a session gets 401 with a `WWW-Authenticate` challenge. An API answers 401 with `insufficient_user_authentication` (RFC 9470).

## Signed-out pages

`auth.Guards.SignedOut("/home")` passes a request without a session, and sends a signed-in user to the path that you give. It serves pages such as the login page of the [hosted login](web-components.md). In that mode `auth.Guards.Login(signIn)` sends a browser page load without a session to the login page of your application, and answers any other request with 401 and a challenge.
