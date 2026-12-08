---
"@zitadel/sdk-core": minor
"@zitadel/sdk-react": minor
"@zitadel/sdk-vue": minor
"@zitadel/sdk-solid": minor
"@zitadel/sdk-svelte": minor
"@zitadel/sdk-angular": minor
"@zitadel/sdk-qwik": minor
"@zitadel/sdk-next": minor
"@zitadel/sdk-nuxt": minor
"@zitadel/sdk-sveltekit": minor
"@zitadel/sdk-solid-start": minor
"@zitadel/sdk-tanstack-start": minor
"@zitadel/sdk-qwik-router": minor
---

Every UI SDK exports hooks for the signed-in person's own data: the profile, sessions, passkeys, linked identities, consents, password state, personal access tokens, teams and projects. Each hook reads through a shared nanostores store in `@zitadel/sdk-core`, so the page makes one request per resource and every component that uses it shows the same answer. Every meta-framework SDK re-exports the same hooks from its components entry, and its server entry exports `getMe`, which reads the same data on the server: it resolves to `null` when nobody is signed in, and otherwise to an object with one method per hook, such as `profile()` or `sessions()`, which takes the hook's options and resolves with the hook's data. `@zitadel/sdk-core/me` holds the shared read behind it. Writes are not exposed yet.
