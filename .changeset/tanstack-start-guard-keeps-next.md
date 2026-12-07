---
"@zitadel/cli": patch
"@zitadel/sdk-tanstack-start": patch
---

A signed-out visit to the protected profile page in a TanStack Start app now returns the visitor to that page after sign-in when they reach it through an in-app link. Before, the link sent them to a bare `/login` and they lost the page they had asked for.

**Upgrading existing apps:** `src/routes/profile.tsx` written by an earlier `zitadel setup` still redirects to a bare `/login`. In its `beforeLoad`, pass `{ location }` and change the redirect to `throw redirect({ to: "/login", search: { next: location.publicHref } })`.
