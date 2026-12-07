---
"@zitadel/api": minor
"@zitadel/components": patch
"@zitadel/sdk-core": patch
---

A sign-in or sign-out in one tab of a site now reaches its other open tabs. Once a sign-in completes, or a sign-out ends the session, each tab that shows the session reads it again on a `BroadcastChannel` named `zitadel-session`, so `useSession()`, `useUser()`, `sessionStore()` and the `<zitadel-session>` and `<zitadel-logout>` elements update without a reload. A tab that has no `BroadcastChannel`, such as an older Safari, reads the session again when it becomes visible. The channel carries only `signed-in` or `signed-out`, never a token or an identity. The server-seeded `useAuth()` of Next.js and Nuxt stays a snapshot of the page's request, as documented. The new `@zitadel/api/runtime/session-channel` entry exports `announceSessionChange` and `onSessionChange`.
