---
"@zitadel/api": patch
"@zitadel/components": minor
"@zitadel/sdk-core": minor
"@zitadel/sdk-angular": minor
"@zitadel/sdk-next": minor
"@zitadel/sdk-nuxt": minor
"@zitadel/sdk-qwik": minor
"@zitadel/sdk-qwik-router": minor
"@zitadel/sdk-react": minor
"@zitadel/sdk-solid": minor
"@zitadel/sdk-solid-start": minor
"@zitadel/sdk-svelte": minor
"@zitadel/sdk-sveltekit": minor
"@zitadel/sdk-tanstack-start": minor
"@zitadel/sdk-vue": minor
---

Every SDK now exports `signIn()` and `signOut()`, plain functions that send the browser to your login page and end the session from your own buttons. When `signOut()` ends a session, it fires `zitadel-signout` on `document`, the event the sign-out buttons fire. See [Session, user and account hooks](https://preview.zitadel.com/docs/sdks/hooks).

The session hooks, `signOut()` and the `<zitadel-session>` and `<zitadel-logout>` widgets now share one session per page, so a sign-out through any of them shows in all of them at once. Dispatching `zitadel-signout` yourself no longer makes them read the session again; call `refresh()` for that.

A sign-out button that is removed from the page while its request is running still follows its `post-sign-out-url`, like `signOut({ redirectTo })`.

**Breaking:** nothing waits for the listeners of `zitadel-signout` any more, and its detail no longer carries `waitUntil`. If something must finish before the user leaves, do it before you call `signOut()`. With `<zitadel-logout>` or `<zitadel-session>`, leave out `post-sign-out-url` and navigate yourself from the listener once your work is done.

**Breaking:** `@zitadel/sdk-core/session` no longer exports `getSession` and `ZitadelGetSessionOptions`; read the session with `sessionStore()` or `useSession()`.
