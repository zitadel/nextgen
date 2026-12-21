---
"@zitadel/sdk-astro": minor
---

Add `@zitadel/sdk-astro`, the SDK for Astro. `createZitadelMiddleware` proxies `/__nextgen/*` same-origin, verifies the session on every on-demand request and guards `protectedRoutes`, and `getAuth` and `getMe` read the verified session and the signed-in user's own data in a page or endpoint. The `./components` entry registers the `<zitadel-login>`, `<zitadel-logout>` and `<zitadel-session>` elements for plain tags in an `.astro` page and exports the shared `sessionStore` and `userStore` for scripts and islands. Astro has no component lifecycle, so the SDK has no `use*` hooks.
