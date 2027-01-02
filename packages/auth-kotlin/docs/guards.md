# Guards

A `ZitadelGuard` decides about one request: it lets the request go on, redirects it or refuses it. In Ktor, `ZitadelGuardPlugin` runs a guard before the handler of a route, and the `zitadel` provider runs one for an `authenticate` block. Build guards with `auth.guards()`.

A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.

Only a browser page load is sent to the login. A page load is a `GET` or `HEAD` request with no `Authorization` header whose `Accept` header names `text/html`. A wildcard such as `*/*` does not make a page load. Any other request without a session gets 401 with a `WWW-Authenticate` challenge, at the login, role, scope, permission, step-up and actor guards alike. The challenge is `Bearer`, or `DPoP` when the guard carries a DPoP proof checker; a reject guard that allows bearer tokens sends both.

| Guard | Lets through |
| --- | --- |
| `guards().login()` | a signed-in user; others go to the login |
| `guards().login(signIn)` | the same, with sign-in options for this guard only |
| `guards().signedOut()`, `guards().signedOut(redirectTo)` | a caller without a session; a signed-in user goes to `/` or to `redirectTo` |
| `guards().reject()`, `guards().reject(options)` | a signed-in user; others are refused with a status, never redirected |
| `guards().role(role)`, `role(role, options, team)` | a caller with the role, in the team of the caller or in the given team |
| `guards().scope(scope)`, `scope(scope, options)` | a caller with the scope |
| `guards().permission(action)`, `permission(action, object)` | a caller whom the permissions allow |
| `guards().stepUp(assurance)`, `stepUp(assurance, first)` | a login that is recent or strong enough |
| `guards().actor(allowed)` | a caller that acts for nobody, or for one of the listed users |

```kotlin
val role = auth.guards().role(ZitadelRole.of("admin"))
val read = auth.guards().scope(ZitadelScope.of("orders:read"))
val pay = auth.guards().stepUp(ZitadelAssurance(true, 300L, null))
```

The role, scope, permission and step-up guards with no options are browser guards: the login handles a page load and a refusal handles any other request. With options that name a caller kind, an expectation or proof checkers, the guard is an API guard and never redirects.

```kotlin
val api = ZitadelRejectOptions.of(ZitadelExpectation(ZitadelIssuer.of(issuer), ZitadelAudience.of(audience)))
val payApi = auth.guards().stepUp(ZitadelAssurance.withMfa(), auth.guards().reject(api))
```

A service token passes a guard only when its options name `ZitadelPrincipalKind.SERVICE`:

```kotlin
val machine =
    ZitadelRejectOptions.of(
        ZitadelExpectation(ZitadelIssuer.of(issuer), ZitadelAudience.of(audience)),
        ZitadelPrincipalKind.SERVICE,
    )
```

A role name must not be empty. `ZitadelRole.of("")` is refused with `config_invalid` for the field `role`, so no guard is built with an empty name, and an empty name in the roles claim of a token is left out.

A guard refuses a `POST`, `PUT`, `PATCH` or `DELETE` that a browser sends with a session for another origin, also for another subdomain of your site. It answers 403. A request with a token is not affected.

Guards that run one after another approve one caller. Each later role, step-up and actor check runs on the caller that the first guard found. Two guards that find different callers refuse the request with 403 and the error `permission_missing`.

## Refusals in Ktor

A refusal without a body is sent as its bare status with its headers, so an application's `StatusPages` status handler receives it. A refusal of a signed-in caller who is not allowed, such as a missing role, is reported with invalid credentials and not as a caller that did not sign in. `ZitadelKtor.refusal(call)` returns the refusal that answered the call, with its status and its error code, for a status handler to read:

```kotlin
install(StatusPages) {
    status(HttpStatusCode.Forbidden) { call, status ->
        val code = ZitadelKtor.refusal(call)?.code?.wire()
        call.respondText("refused: $code", status = status)
    }
}
```

## Ask for a stronger login

```kotlin
val pay = auth.guards().stepUp(ZitadelAssurance(true, 300L, null))
```

A browser page load is sent to a new login. Any other request answers 401 with the error `insufficient_user_authentication` (RFC 9470) and a `WWW-Authenticate` challenge. `ZitadelAssurance.withMfa()` asks for a second factor only.

## Signed-out pages

`auth.guards().signedOut("/home")` passes a request without a session, and sends a signed-in user to the local path that you give. A path that is not local, or a path that is the page itself, is refused with a configuration error. In the hosted mode `auth.guards().login(signIn)` sends a page load without a session to the login page of your application, with the sign-in options of that guard.

## Own guards

`ZitadelGuard` is a `fun interface`, so a guard of your own is a lambda of the request and the context. Use one `ZitadelGuardContext` for all the guards of a request. Check yours with `ZitadelGuardContract.verify(guard)`.

## Actor guard

```kotlin
val support = auth.guards().actor(listOf(ZitadelUserId.of("support-1")))
```

A guard refuses a caller that acts for another user, unless the actor is one of the listed users. A caller that acts for nobody passes.
