---
"@zitadel/cli": minor
---

The dev proxy `zitadel setup` writes for the single-page apps (React, Vue, Solid, Svelte, Qwik) now serves your project's OAuth issuer, as the server SDKs' proxies do. Its metadata answers at `/.well-known/oauth-authorization-server/__nextgen/oauth/<project id>`, every request carries the forwarded prefix and the login path, and OAuth paths of any other project answer `404`. The proxy is `zitadel.js` in your project root: Vite's config imports it, and Angular's `proxy.conf.cjs` loads it with `require`. The next `zitadel setup` or `zitadel doctor --fix` writes both in an existing app.

The Angular dev proxy (`proxy.conf.cjs`) gets the same routing, and `zitadel setup` rewrites it whole when it predates the change. Angular needs `zitadel.js` to load as an ES module, so `package.json` must not set `"type": "commonjs"`, and Angular gets `zitadel.js` alone, without its declaration. The Angular wrapper loads `zitadel.js` with `require`, which needs Node 22.12 or newer; the Angular CLI itself needs 22.22.3 or newer. The file is replaced on every `setup` and `doctor --fix`, so keep changes to it in your own code. Setup refuses a Vite config written as a function, `defineConfig(() => ...)`: write the config as an object.

`zitadel.js` and `zitadel.d.ts` are managed files: setup, `doctor --fix` and `upgrade` replace them only while they carry the managed marker, and stop with `E_CONFLICT` at a file of your own with the same name unless `--force` is given. An app's own `proxy.conf.cjs` stops `setup` with `E_CONFLICT`: move its entries into `proxy.conf.local.cjs`, which the managed wrapper spreads in, then delete `proxy.conf.cjs` and run `setup` again. A proxy an older CLI wrote into `vite.config.*` is cut and replaced by `doctor --fix`, and a Vite config keeps its own `loadEnv` import in use.

A missing or invalid `ZITADEL_URL` or `ZITADEL_PROJECT_SECRET` no longer stops the dev server or `vite build` at startup. The proxy answers `500` with the variable's name for the requests it cannot serve: every request for an invalid `ZITADEL_URL`, such as one with a path, and the sign-in exchange without a secret.

The Angular app component imports `ZitadelLoginComponent` and `ZitadelSessionComponent`, the names the pinned `@zitadel/sdk-angular` exports, so a fresh scaffold compiles.
