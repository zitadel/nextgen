---
"@zitadel/components": minor
"@zitadel/sdk-core": minor
"@zitadel/sdk-react": minor
"@zitadel/sdk-vue": minor
"@zitadel/sdk-svelte": minor
"@zitadel/sdk-solid": minor
"@zitadel/sdk-qwik": minor
"@zitadel/sdk-angular": minor
"@zitadel/sdk-next": minor
"@zitadel/sdk-nuxt": minor
"@zitadel/sdk-sveltekit": minor
"@zitadel/sdk-solid-start": minor
"@zitadel/sdk-qwik-router": minor
"@zitadel/sdk-tanstack-start": minor
---

`<zitadel-my-passkeys>` asks for an optional name before a passkey is added and sends it with the registration, shows when each passkey was last used or that it was never used, and renames a passkey in its row with `PATCH /users/me/passkeys/{passkey_id}`. A server refusal of a name shows the server's message.

Every `<zitadel-my-*>` element and `<zitadel-my-profile>` take a `sign-in-url` attribute (`signInUrl` in the SDKs). When a change needs a recent sign-in, such as unlinking an account in `<zitadel-my-accounts>` or adding or removing a passkey, the section shows a "Sign in again" link to that page. The link carries the page the visitor is on in its `next` parameter and keeps the parameters the sign-in page already has. Only `http` and `https` addresses become links; without the attribute the section shows the message alone.
