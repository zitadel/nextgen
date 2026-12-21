---
"@zitadel/sdk-core": minor
"@zitadel/sdk-react": minor
"@zitadel/sdk-vue": minor
"@zitadel/sdk-solid": minor
"@zitadel/sdk-svelte": minor
"@zitadel/sdk-qwik": minor
"@zitadel/sdk-angular": minor
"@zitadel/sdk-remix": minor
"@zitadel/sdk-next": minor
"@zitadel/sdk-nuxt": minor
"@zitadel/sdk-sveltekit": minor
"@zitadel/sdk-solid-start": minor
"@zitadel/sdk-tanstack-start": minor
"@zitadel/sdk-qwik-router": minor
"@zitadel/sdk-astro": minor
"@zitadel/server": patch
---

Add `onSignedIn(callback)` and `onSignedOut(callback)` to every SDK, beside `signIn()` and `signOut()`. Each is a plain function that returns the function that stops listening, and neither is a hook. They call your code when the user signs in or out while the page is open, once for each change however it happens: `signOut()`, a widget that signs in without leaving the page, another tab of the site, or a session read that finds a different answer. `onSignedIn` receives the session as `sessionStore()` holds it. A change from one user straight to another counts as a sign-out followed by a sign-in. `signIn()` navigates away, so the page that calls it hears nothing, and the page it reaches loads already signed in. Neither is called for a page that loads already signed in or signed out, nor while the session is `loading` or in `error`. You can call them before `configureZitadel()`; they start listening once the project is known. A callback that throws is reported with `console.error` and stops neither the other callbacks nor the session store. On a server they do nothing. The meta-framework SDKs re-export them from their `components` entry, and the Angular SDK exports them as plain functions with no injection.
