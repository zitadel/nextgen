---
"@zitadel/sdk-core": minor
"@zitadel/sdk-next": minor
"@zitadel/sdk-nuxt": minor
"@zitadel/sdk-sveltekit": minor
"@zitadel/sdk-solid-start": minor
"@zitadel/sdk-tanstack-start": minor
"@zitadel/sdk-qwik-router": minor
"@zitadel/sdk-astro": minor
"@zitadel/sdk-remix": minor
---

Add `ensureAuthenticated()` and `ensureUnauthenticated()` to the eight full-stack SDKs. `ensureAuthenticated()` stops a signed-out request inside a page, loader or action by redirecting to `loginPath` (default `/login`) with the page in `?next=`, never redirects when the session cannot be read (it answers `503`, and Next.js throws `E_ZITADEL_ENSURE_SESSION_UNKNOWN` because a page cannot set a status), and returns the signed-in state so `session` needs no null check. `ensureUnauthenticated()` sends a signed-in visitor to `redirectTo` (default `/`) and keeps a request with a pending sign-in open. Astro returns `{ redirect: Response }` because it cannot throw a redirect. `sdk-core` holds the decisions in `decideEnsureAuthenticated()` and `decideEnsureUnauthenticated()`. Both take an optional `pageUrl`, the page the visitor asked for, for a request whose own URL is not the page, such as a server function that a client-side navigation calls; only its path and query are used. `ensureAuthenticated()` also takes `basePath`, the base path of the app, so a sign-in page behind the guard is found. `ensureUnauthenticated()` throws `E_ZITADEL_ENSURE_REDIRECT_LOOP` when the page is its own `redirectTo`, and refuses a `redirectTo` that leaves the origin of the request.
