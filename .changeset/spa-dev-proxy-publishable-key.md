---
"@zitadel/cli": minor
---

The dev proxy `zitadel setup` writes for the single-page apps (React, Vue, Solid, Svelte, Qwik) and for Angular is now a plain rewrite of `/__nextgen` to your Zitadel server. It adds no credential: the browser sends the project's publishable key on sign-in, and the app passes it to the SDK. `zitadel setup` writes the key to `.env.local` as `VITE_ZITADEL_PUBLISHABLE_KEY` for the Vite apps and as `ZITADEL_PREVIEW_TOKEN` for Angular. The next `zitadel setup` or `zitadel doctor --fix` replaces an earlier proxy.
