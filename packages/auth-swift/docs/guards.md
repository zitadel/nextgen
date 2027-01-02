# Guards

A guard decides about one request: proceed, redirect, or refuse. `wrap` puts a guard before a handler. With Hummingbird and Vapor, `protect` of the adapter guard does the same.

```swift
let admin = try auth.guards.role(ZitadelRole("admin"))
return await admin.wrap(request) { _, caller in
    ZitadelHttpResponse(status: 200, body: Data((caller.principal?.id.value ?? "").utf8))
}
```

| Guard | Proceeds when |
| --- | --- |
| `login()` | the request has a session. A browser page load without one is redirected to the login |
| `reject(options)` | the request has a session or a token. It never redirects. With `checkers`, it also checks proofs |
| `role`, `scope`, `permission` | the caller holds the role, scope, or action |
| `stepUp` | the login is strong or recent enough |
| `actor()` | someone acts for the user |
| `ZitadelAllGuards` | every guard of the list proceeds |
| `signedOut()` | the request has no session |

A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.

Guards that run after each other approve one caller. Every role, step-up and actor check runs on the caller that the chain returns. A guard or middleware that finds a different caller than an earlier step approved is refused, inside `ZitadelAllGuards` and across stacked guards and middleware.

A service token passes a guard only with `callers: [.service]` and an expectation.

A guard refuses a `POST`, `PUT`, `PATCH` or `DELETE` with a session when a browser sends it for another origin. It answers 403. A request with a token is not affected. `ZitadelSessionMiddleware` gives such a request no session and no caller either.

With `ZitadelAllGuards`, a `login()` after a guard that found a service caller does not pass that caller: the service token needs a guard that accepts services.

When the handler of an adapter guard (`protect`) throws, the error becomes the response, with its status. The renewed session cookies still go out with it. With Hummingbird, only an error that conforms to `HTTPResponseError` keeps its status; another error is thrown on and its cookies are not sent.

## Ask for a stronger login

```swift
let pay = try auth.guards.stepUp(ZitadelAssurance(mfa: true, maxAgeSeconds: 300))
// For an API, name its guard. The caller then gets a challenge instead of a login page.
let payApi = try auth.guards.stepUp(ZitadelAssurance(mfa: true), first: auth.guards.reject())
```

Only a browser page load is redirected. It is a `GET` or `HEAD` that accepts `text/html` and has no `Authorization` header. A `*/*` accept does not count. Any other request is answered with 401 and a `WWW-Authenticate` challenge, and it is never redirected. That holds for the login, role, scope, permission, step-up and actor guards. A step-up guard answers an API 401 with `insufficient_user_authentication` (RFC 9470).

## Signed-out pages

`auth.guards.signedOut(redirectTo: "/home")` passes a request without a session, and sends a signed-in user to the path that you give. It serves pages such as the login page of the [hosted login](web-components.md).

A guard refuses an option that it would not read with `config_invalid` and the name of the option in `field`.
