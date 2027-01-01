---
"@zitadel/cli": minor
"@zitadel/testing": minor
---

`zitadel check` (preview) makes the sign-in calls your app's server makes, `createSignIn`, `verifySignIn` and `createSignUp`, as each of the people your settings have to let in, and names the setting that keeps somebody out. `data.login` is `calls` then, and `app` when the checks go through the pages of an app named in `.zitadel/checks.json`. A `--baseline` that still has login flows in `.zitadel/flows/` is compared without them. `runChecks()` and `listChecks()` of `@zitadel/testing/checks` do the same. See [Check a login change](https://preview.zitadel.com/docs/guides/check-login-changes).
