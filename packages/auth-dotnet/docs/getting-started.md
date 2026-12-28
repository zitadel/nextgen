# Getting started

## Install

Add a project reference to `src/Zitadel.Auth.AspNetCore` until the packages are released.

## Configure

Set the variables of the [README](../README.md#configuration).

Build one `ZitadelAuth` for the application. Building it does no network call; `ReadyAsync` reads the metadata and keys, so that a wrong address fails at start.

```csharp
var auth = new ZitadelAuth(ZitadelAuthConfig.FromEnv());
await auth.ReadyAsync();
```

With more than one server, give a shared `IZitadelCache` and `IZitadelLocker` in `ZitadelAuthOptions`.

## Serve the login routes

`UseZitadel` serves the routes `/auth/login`, `/auth/callback`, `/auth/logout`, `/auth/logout/callback` and `/auth/backchannel-logout`, and opens the session of every other request. Without ASP.NET Core, pass `HttpRequestMessage` to `auth.Routes().HandleAsync`.

## Supported frameworks

| Framework | Package | Tested |
| --- | --- | --- |
| ASP.NET Core | `Zitadel.Auth.AspNetCore` | Yes |

"Tested" means that a test of this repository runs the framework. "Compiled only" means that the adapter is built but no test runs it.

See [frameworks](frameworks.md).

On ZITADEL v4, access tokens carry the project ID as audience. Set the `audiences` of an API to the project ID.
