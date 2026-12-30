---
"@zitadel/cli": minor
"@zitadel/testing": minor
---

`zitadel check` (preview) can check a login your app draws itself. Name the app under `"app"` in `.zitadel/checks.json`, and the checks start it, walk its own sign-in and sign-up pages in Chromium, and explain what kept somebody out. It takes `playwright` in the project. See [Check a login your app draws](https://preview.zitadel.com/docs/guides/check-login-changes#check-a-login-your-app-draws). `runChecks()` of `@zitadel/testing/checks` does the same.
