---
"@zitadel/cli": minor
---

The dev proxy `zitadel setup` writes for the single-page apps (React, Vue, Solid, Svelte, Qwik) now serves your project's OAuth issuer, as the server SDKs' proxies do. Its metadata answers at `/.well-known/oauth-authorization-server/__nextgen/oauth/<project id>`, every request carries the forwarded prefix and the login path, and OAuth paths of any other project answer `404`. The proxy is `zitadel.js` in your project root: Vite's config imports it, and Angular's `proxy.conf.cjs` loads it with `require`. The next `zitadel setup` or `zitadel doctor --fix` writes both in an existing app.

The Angular dev proxy (`proxy.conf.cjs`) gets the same routing, and `zitadel setup` rewrites it whole when it predates the change. Angular needs `zitadel.js` to load as an ES module, so `package.json` must not set `"type": "commonjs"`.

A missing or invalid `ZITADEL_URL` or `ZITADEL_PROJECT_SECRET` no longer stops the dev server or `vite build` at startup. The proxy answers `500` with the variable's name for the requests it cannot serve: every request for an invalid `ZITADEL_URL`, such as one with a path, and the sign-in exchange without a secret.
