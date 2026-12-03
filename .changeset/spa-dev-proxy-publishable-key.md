---
"@zitadel/cli": minor
---

The dev proxy `zitadel setup` writes for the single-page apps (React, Vue, Solid, Svelte, Qwik) and for Angular is now a plain rewrite of `/__nextgen` to your Zitadel server. It adds no credential: the browser sends the project's publishable key on sign-in, and the app passes it to the SDK. It also forwards the OAuth metadata path and names the proxy path in `X-Forwarded-Prefix`, so the OAuth issuer stays under `/__nextgen`. Setup writes the key to `.env.local` as `ZITADEL_PUBLISHABLE_KEY` for every SPA (the Vite apps also get `VITE_ZITADEL_PUBLISHABLE_KEY` for the browser), replacing `ZITADEL_PREVIEW_TOKEN`. On `localhost`, the app and a local console share one session cookie again, and a browser that held a session from the earlier proxy signs in again after the upgrade. The next `zitadel setup` or `zitadel doctor --fix` replaces an earlier proxy.
