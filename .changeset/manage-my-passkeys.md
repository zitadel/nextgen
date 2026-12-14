---
"@zitadel/server": minor
"@zitadel/api": minor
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

A signed-in person adds and removes their own passkeys with `POST /users/me/passkeys/registrations`, its finish call and `DELETE /users/me/passkeys/{passkey_id}`. The new `<zitadel-my-passkeys>` element, exported as `ZitadelMyPasskeys`, lists them in the passkeys tab of `<zitadel-my-profile>`. See https://preview.zitadel.com/docs/reference/api/users.
