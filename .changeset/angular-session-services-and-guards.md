---
"@zitadel/sdk-angular": minor
---

Add `ZitadelSessionService` and `ZitadelUserService`, root services for reading the session and the user, and the route guards `signedIn()` and `signedOut()` in the new `@zitadel/sdk-angular/router` entry (`@angular/router` is an optional peer). All of them, `injectSession()` and `injectUser()` read the store of the new `ZITADEL_SESSION_STORE` injection token, so an app or a test can provide its own. Calling `injectSession()`, `injectUser()` or an `injectMy*` function in a route guard, a resolver or a root service no longer adds a subscription on every call. Called in a root service, a guard or a resolver, these functions can show the session's answer while a server-rendered page hydrates; in a component they still hydrate as `loading`.
