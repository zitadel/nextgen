---
"@zitadel/cli": minor
---

The dev proxy `zitadel setup` writes for the single-page apps (React, Vue, Solid, Svelte, Qwik) now serves your project's OAuth issuer, as the server SDKs' proxies do. Its metadata answers at `/.well-known/oauth-authorization-server/__nextgen/oauth/<project id>`, every request carries the forwarded prefix and the login path, and OAuth paths of any other project answer `404`. The proxy moved out of `vite.config` into a managed `zitadel-proxy.mjs` beside it, which the config imports; the next `zitadel setup` or `zitadel doctor --fix` makes that change in an existing app.

The Angular dev proxy (`proxy.conf.cjs`) gets the same routing, and `zitadel setup` rewrites it whole when it predates the change.
