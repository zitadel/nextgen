---
"@zitadel/components": patch
"@zitadel/sdk-core": patch
---

A sign-in or sign-out in one tab of a site now reaches its other open tabs. Once a sign-in completes, or a sign-out ends the session, the components post `signed-in` or `signed-out` on a `BroadcastChannel` named `zitadel-session`, and the components in every other tab fire a `zitadel-session-changed` event on the document. The `<zitadel-session>` and `<zitadel-logout>` elements and the SDK stores (`useSession()`, `useUser()`, `sessionStore()`) read the session again on it, so they update without a reload. A tab that has no `BroadcastChannel`, such as an older Safari, fires the event when it becomes visible again. The message carries only `signed-in` or `signed-out`, never a token or an identity. A `<zitadel-session>` or `<zitadel-logout>` element that is attached again now reads the session again, and drops a load error once a later read succeeds. The server-seeded `useAuth()` of Next.js and Nuxt stays a snapshot of the page's request, as documented.
