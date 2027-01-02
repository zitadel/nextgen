# Frameworks

The library works with `HttpRequestMessage` and `HttpResponseMessage`, and `Zitadel.Auth.AspNetCore` adapts it to ASP.NET Core.

| Framework | How it connects |
| --- | --- |
| ASP.NET Core | `UseZitadel`, `RequireZitadel` and the `AddZitadel` authentication scheme |

Any other host that can give an `HttpRequestMessage` and take an `HttpResponseMessage` can use `auth.Routes()`, `auth.Middleware()` and the guards. No test of this repository runs another host.

## ASP.NET Core

`UseZitadel` serves the routes of the library and opens the session of every other request. `RequireZitadel` puts a guard before an endpoint.

```csharp
var builder = WebApplication.CreateBuilder(args);
var auth = new ZitadelAuth(ZitadelAuthConfig.FromEnv());
builder.Services.AddZitadelAuth(auth);

var app = builder.Build();
app.UseZitadel();
app.MapGet("/orders", (HttpContext context) => context.GetZitadelSession()!.UserId.Value)
    .RequireZitadel(auth.Guards.Login());
app.MapGet("/", (HttpContext context) => context.GetZitadelSession()?.UserId.Value ?? "guest");
app.Run();
```

For `[Authorize]`, add the scheme with `builder.Services.AddAuthentication().AddZitadel(api)`. The scheme reads the bearer token only, never the session cookie, so it is for API endpoints. Name it on each endpoint with `[Authorize(AuthenticationSchemes = "Zitadel")]` when the app has other schemes. Pages that read the session use `RequireZitadel`.

## Other hosts

```csharp
var routes = auth.Routes();
var response = await auth.Middleware().HandleAsync(request, (inner, context, cancellation) =>
    Task.FromResult(new HttpResponseMessage { Content = new StringContent(context.Session?.UserId.Value ?? "nobody") }));
```
