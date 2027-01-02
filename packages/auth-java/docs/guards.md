# Guards

A `ZitadelGuard` decides about one request: proceed, redirect or refuse. `ZitadelGuardFilter` runs it in a servlet application, and `ZitadelGuardFilter` or `ZitadelGuardFeature` of `com.zitadel.auth.jaxrs` in a Jakarta REST one.

A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.

Only a browser page load is sent to the login. A page load is a `GET` or `HEAD` that accepts `text/html` and has no `Authorization` header. Any other request without a session gets 401 with a `WWW-Authenticate` challenge, at the login, role, scope, permission, step-up and actor guards alike.

| Guard | Lets through |
| --- | --- |
| `guards().login()` | a signed-in user; others go to the login |
| `guards().signedOut()` | a caller without a session |
| `guards().reject()` | a signed-in user; others are refused |
| `guards().role(role)`, `scope(scope)` | a caller with the role or scope |
| `guards().permission(action)` | a caller whom the decider allows |
| `guards().stepUp(assurance)` | a recent or stronger login |
| `guards().actor(users)` | impersonation by the listed users only |

```java
Filter admin = new ZitadelGuardFilter(auth.guards().role(ZitadelRole.of("admin")));
```

A service token passes a guard only with `ZitadelRejectOptions.of(expectation, ZitadelPrincipalKind.SERVICE)`.

A guard refuses a `POST`, `PUT`, `PATCH` or `DELETE` with a session when a browser sends it for another origin, also for another subdomain of your site. It answers 403, and the session filter gives that request no session or user either. A request with a token is not affected.

A guard always runs the guards inside it, also after the session filter. Only `ZitadelAllGuards` hands the caller of one guard to the next, so that a proof is checked once.

`login()` reuses the caller of an earlier guard only when that caller is a user, so a service token that an earlier guard accepted is refused at the login. Guards that run after each other approve one caller. Every role, step-up and actor check runs on the caller that the chain returns. Two guards that find different callers refuse the request, inside `ZitadelAllGuards` and across stacked guards and filters. The session filter refuses a session of another caller than an earlier step approved; a request with a token does not read its session at all. Code that calls `ZitadelSessionMiddleware.open` itself passes the context of the request as the second argument, `open(request, earlier)`, so that another caller is refused.

## Ask for a stronger login

```java
ZitadelGuard pay = auth.guards().stepUp(new ZitadelAssurance(true, 300L, null));
// For an API, name its guard. The caller then gets a challenge instead of a login page.
ZitadelGuard payApi = auth.guards().stepUp(ZitadelAssurance.withMfa(), auth.guards().reject());
```

A browser page load is sent to a new login. Any other request answers 401 with `insufficient_user_authentication` (RFC 9470) and a `WWW-Authenticate` challenge.

## Signed-out pages

`auth.guards().signedOut("/home")` passes a request without a session, and sends a signed-in user to the path that you give. It serves pages such as the login page of the [hosted login](web-components.md). In that mode `auth.guards().login(signIn)` sends a page load without a session to the login page of your application.

A guard refuses an option that it would not read: it throws `config_invalid` with the name of the option in `field()`.

Write your own as a lambda of `(request, context)`. Use one `ZitadelGuardContext` for all guards of a request. Check yours with `ZitadelGuardContract`.
