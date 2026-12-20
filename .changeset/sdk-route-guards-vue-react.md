---
"@zitadel/sdk-core": minor
"@zitadel/sdk-vue": minor
"@zitadel/sdk-react": minor
"@zitadel/sdk-angular": minor
---

Add the route guards `signedIn()` and `signedOut()` to `@zitadel/sdk-vue` and `@zitadel/sdk-react`, with the options `loginPath` and `redirectTo` and error codes shared with the Angular guards. In Vue, use them as the `beforeEnter` of a route. In React Router, use them as the `loader` of a route, or as the `clientLoader` in framework mode. `signedIn()` redirects a signed-out visitor to `/login` with the requested page in `?next=` and never redirects when the session cannot be read. `sdk-core` holds the decisions in an internal `guardRoute()` and exports the types `ZitadelSignedInOptions` and `ZitadelSignedOutOptions`. The Angular guards now use the same decision: they refuse a `loginPath` or `redirectTo` that is not a router path, leave an earlier `next` out of the new one, and `signedOut()` opens its own `redirectTo` page with any query instead of redirecting to drop it.
