---
"@zitadel/cli": minor
"@zitadel/testing": minor
---

`zitadel check` (preview) checks a project that stores no login flow. It makes the sign-in calls your app's server makes, `createSignIn`, `verifySignIn` and `createSignUp`, as each of the people your settings have to let in, and names the setting that keeps somebody out. `data.login` is `calls` then. To have your app's own pages checked too, name the app under `"app"` in `.zitadel/checks.json`. `runChecks()` and `listChecks()` of `@zitadel/testing/checks` do the same, and take `login: "flow"` or `login: "calls"` to pick one. See [Check a login change](https://preview.zitadel.com/docs/guides/check-login-changes).
