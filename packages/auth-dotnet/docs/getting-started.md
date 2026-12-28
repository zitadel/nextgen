# Getting started

Add a project reference to `src/Zitadel.Auth.AspNetCore` until the packages are released. Set the variables of the [README](../README.md#configuration).

Build one `ZitadelAuth` for the application. Building it does no network call; `ReadyAsync` reads the metadata and keys, so that a wrong address fails at start.

```csharp
var auth = new ZitadelAuth(ZitadelAuthConfig.FromEnv());
await auth.ReadyAsync();
```

`UseZitadel` serves the routes `/auth/login`, `/auth/callback`, `/auth/logout`, `/auth/logout/callback` and `/auth/backchannel-logout`, and opens the session of every other request. Without ASP.NET Core, pass `HttpRequestMessage` to `auth.Routes().HandleAsync`.

With more than one server, give a shared `IZitadelCache` and `IZitadelLocker` in `ZitadelAuthOptions`.
