---
"@zitadel/sdk-angular": minor
---

Add `ZitadelSessionService` and `ZitadelUserService`, root services for reading the session and the user, and the route guards `signedIn()` and `signedOut()` in the new `@zitadel/sdk-angular/router` entry (`@angular/router` is an optional peer). Calling `injectSession()`, `injectUser()` or an `injectMy*` function in a route guard, a resolver or a root service no longer adds a subscription on every call.
