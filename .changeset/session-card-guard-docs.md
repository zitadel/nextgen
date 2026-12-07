---
"@zitadel/sdk-qwik-router": patch
"@zitadel/sdk-solid-start": patch
"@zitadel/sdk-sveltekit": patch
"@zitadel/sdk-tanstack-start": patch
---

The READMEs of the TanStack Start, SvelteKit, SolidStart and Qwik Router SDKs no longer say that the `ZitadelSession` card sends a signed-out visitor to its `postSignOutUrl` on client-side navigation. The card shows no one signed in and stays on the page; it goes to `postSignOutUrl` only after its sign-out button is pressed, so guard a route as each README shows. The Qwik Router README also explains that Qwik Router answers `/login` with a redirect to `/login/`, and how to skip it.
