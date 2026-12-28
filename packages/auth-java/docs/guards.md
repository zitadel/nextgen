# Guards

A `ZitadelGuard` decides about one request: proceed, redirect or refuse. `ZitadelGuardFilter` runs it in a servlet application, and `ZitadelGuardFilter` or `ZitadelGuardFeature` of `com.zitadel.auth.jaxrs` in a Jakarta REST one.

| Guard | Lets through |
| --- | --- |
| `guards().login()` | a signed-in user; others go to the login |
| `guards().signedOut()` | a caller without a session |
| `guards().reject()` | a signed-in user; others are refused |
| `guards().role(role)`, `scope(scope)` | a caller with the role or scope |
| `guards().permission(action)` | a caller whom the decider allows |
| `guards().stepUp(assurance)` | a recent or stronger login |
| `guards().actor(users)` | impersonation by the listed users only |

Write your own as a lambda of `(request, context)`. Use one `ZitadelGuardContext` for all guards of a request. Check yours with `ZitadelGuardContract`.
