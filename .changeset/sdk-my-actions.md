---
"@zitadel/components": minor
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
---

Add one-word write actions to the account hooks of every UI SDK. `useMyProfile()` returns `update(fields)`, `useMySessions()` returns `signOut(id)`, `useMyPasskeys()` returns `add({ authAttemptId })`, `rename(id, name)` and `remove(id)`, and `useMyConsents()` and `useMyAccessTokens()` return `remove(id)`. In Angular the hooks are `injectMy*`. An action sends the session cookie and the CSRF token, reads again every hook of its kind when it succeeds, and throws a `ZitadelRuntimeError` with the new codes `E_ZITADEL_ACTION_NO_PROJECT`, `E_ZITADEL_ACTION_INVALID_ARGUMENT`, `E_ZITADEL_ACTION_UNAUTHENTICATED`, `E_ZITADEL_ACTION_FAILED` and `E_ZITADEL_PASSKEY_CEREMONY_FAILED`. Adding a passkey needs an auth attempt that your backend creates. `@zitadel/components` has a new `./webauthn` entry that holds the passkey ceremony, shared with `zl-passkey`. The identity links hook has no action, because the API has no operation to unlink an account yet. The meta-framework SDKs re-export the hooks, so they gain the actions too.
