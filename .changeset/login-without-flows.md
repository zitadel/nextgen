---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/components": minor
"@zitadel/sdk-core": minor
"@zitadel/sdk-angular": minor
"@zitadel/sdk-astro": minor
"@zitadel/sdk-next": minor
"@zitadel/sdk-nuxt": minor
"@zitadel/sdk-qwik": minor
"@zitadel/sdk-qwik-router": minor
"@zitadel/sdk-react": minor
"@zitadel/sdk-remix": minor
"@zitadel/sdk-solid": minor
"@zitadel/sdk-solid-start": minor
"@zitadel/sdk-svelte": minor
"@zitadel/sdk-sveltekit": minor
"@zitadel/sdk-tanstack-start": minor
"@zitadel/sdk-vue": minor
---

`<zitadel-login>` no longer runs a login flow that you store. Your project's user schema, policies and connections decide what a sign-in needs, and the new options `steps`, `first`, `offerPasskey`, `solveCaptcha` and `userSchema` decide how it looks. The new list `x-sign-up` in the user schema says what sign-up asks for. See [Change the login](https://preview.zitadel.com/docs/guides/change-the-login).

**Breaking:** the login's events are `zitadel-login-step`, `-input`, `-complete`, `-redirect` and `-error` instead of `zitadel-flow-*`, and the handlers `onLoginStep` and its siblings instead of `onFlowStep`. `flowPurpose` is now `purpose`, `login` or `register`, and so is the query parameter `flow_purpose`. `resumeFlowId` is `resumeAttemptId`, and the query parameter `flow` is `sign_in`. `flowName`, `teamId` and `previewSuccessStep` are gone, and a passkey is offered after a sign-in only with `offerPasskey`. The types are `ZitadelSignInPurpose` and `ZitadelLogin*` instead of `ZitadelFlow*`.
